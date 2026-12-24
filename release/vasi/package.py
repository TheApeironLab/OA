"""Build and verify the qzt single-platform Vasi application package."""
import argparse
import gzip
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tarfile
import tempfile

import yaml

ROOT = Path(__file__).resolve().parents[2]
DEPLOY = "deploy/apeiron"
REPOS = {"app": "apps/qzt", "mysql": "library/mysql", "redis": "library/redis"}
# Docker Hub multi-platform indexes. Review alongside the Chart's dependency tags.
LOCK = {
    "mysql": ("8.4", "sha256:2eefa37102820b382a2655dd5f0d3c237dc9e7101881cf8606f0552b134676ac"),
    "redis": ("7-alpine", "sha256:7f7d30b7fdd09467bac58198a1f166dd69789d348d4fe859cccb20e0cf287fbe"),
}
ARCHES = ("arm64", "amd64")
VERSION = r"(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)(?:-[0-9A-Za-z.-]+)?"


def check(condition, message):
    if not condition:
        raise ValueError(message)


def checksum(stream, limit=16 << 30):
    digest = hashlib.sha256()
    while block := stream.read(1024 * 1024):
        limit -= len(block)
        check(limit >= 0, "数据超过大小限制")
        digest.update(block)
    return digest.hexdigest()


def sha(path):
    with path.open("rb") as stream:
        return checksum(stream)


def inspect_image(path, arch):
    """Check BuildKit's single-manifest OCI export without unpacking layers."""
    with tarfile.open(path, "r:") as image:
        files = {}
        for member in image:
            if member.isdir():
                continue
            check(member.isfile() and member.name not in files, "镜像中存在特殊文件或重名文件")
            files[member.name] = member

        def read_json(name):
            check(files[name].size <= 4 << 20, "OCI 元数据过大")
            return json.load(image.extractfile(files[name]))

        expected = {"oci-layout", "index.json"}

        def blob(descriptor):
            digest = descriptor["digest"]
            check(re.fullmatch(r"sha256:[a-f0-9]{64}", digest) and not descriptor.get("urls"), "无效镜像摘要")
            name = "blobs/sha256/" + digest[7:]
            expected.add(name)
            check(files[name].size == descriptor["size"] and
                  checksum(image.extractfile(files[name])) == digest[7:], f"镜像内容损坏 {name}")
            return name

        check(read_json("oci-layout") == {"imageLayoutVersion": "1.0.0"}, "无效 OCI layout")
        index = read_json("index.json")
        root, = index["manifests"]
        manifest = read_json(blob(root))
        check(index["schemaVersion"] == manifest["schemaVersion"] == 2 and
              root["mediaType"] == "application/vnd.oci.image.manifest.v1+json", "需要单架构 OCI 镜像")
        config = read_json(blob(manifest["config"]))
        check(config["os"] == "linux" and config["architecture"] == arch, f"{path.name} 架构错误")
        layers = manifest["layers"]
        ids = config["rootfs"]["diff_ids"]
        check(len(ids) == len(layers) > 0, "镜像层数量错误")
        for layer, diff_id in zip(layers, ids):
            check(layer["mediaType"] in ("application/vnd.oci.image.layer.v1.tar+gzip",
                                         "application/vnd.oci.image.layer.v1.tar"), "不支持的镜像层格式")
            with image.extractfile(files[blob(layer)]) as stream:
                content = gzip.GzipFile(fileobj=stream) if layer["mediaType"].endswith("+gzip") else stream
                check("sha256:" + checksum(content) == diff_id, "镜像层 diffID 不匹配")
        check(set(files) == expected, "OCI 归档含多余文件")
        return root["digest"]


def record(path):
    return dict(file=path.name, size=path.stat().st_size, sha256=sha(path))


def image_item(path, role, digest):
    return dict(record(path), format="image", repository=REPOS[role], tag="sha-" + digest[7:], digest=digest)


def index_for(chart, version, images, source):
    item = dict(record(chart), format="chart", name="qzt", version=version, valuesYaml="")
    return dict(schema="vasi.package.v1", application="qzt", version=version,
                items=[item, *images], files=[record(source)])


def binding(item):
    return {key: item[key] for key in ("repository", "tag", "digest")}


def verify(package, arch):
    check(package.with_name(package.name + ".sha256").read_text().strip() ==
          f"{sha(package)}  {package.name}", "外部 SHA256 不匹配")
    with tempfile.TemporaryDirectory() as work:
        folder = Path(work)
        limits = {"source.json": 1 << 20, "vasi-package.json": 1 << 20, "qzt.tgz": 8 << 20}
        limits.update({role + ".oci.tar": 4 << 30 for role in REPOS})
        with tarfile.open(package, "r|gz") as archive:
            for member in archive:
                check(member.isfile() and 0 < member.size <= limits.pop(member.name, 0), "包文件异常 " + member.name)
                with (folder / member.name).open("xb") as target:
                    shutil.copyfileobj(archive.extractfile(member), target)
        check(not limits, f"缺少文件 {list(limits)}")
        source = folder / "source.json"
        metadata = json.loads(source.read_text())
        version = metadata["version"]
        check(re.fullmatch(VERSION, version) and re.fullmatch("[a-f0-9]{40}", metadata["commit"])
              and metadata["platform"] == "linux/" + arch, "来源、版本或目标平台错误")
        images = []
        for role in REPOS:
            path = folder / (role + ".oci.tar")
            images.append(image_item(path, role, inspect_image(path, arch)))
        chart = folder / "qzt.tgz"
        check(json.loads((folder / "vasi-package.json").read_text()) == index_for(chart, version, images, source),
              "Vasi 清单与材料不一致")
        with tarfile.open(chart) as archive:
            info = yaml.safe_load(archive.extractfile("qzt/Chart.yaml"))
            values = yaml.safe_load(archive.extractfile("qzt/values.yaml"))
        check(info["name"] == "qzt" and info["version"] == info["appVersion"] == version, "Chart 版本不一致")
        check(values["global"]["imageRegistry"] == "" and values["vasi"]["complete"] is True
              and values["vasi"]["imageContract"] == "vasi.images.v1" and
              values["images"] == dict(zip(REPOS, map(binding, images))), "Chart 镜像声明不一致")
        print(f"校验通过 qzt {version} linux/{arch} {metadata['commit']}", flush=True)


def export_image(dest, arch, context, dockerfile=None):
    command = ["docker", "buildx", "build", "--platform", "linux/" + arch,
               "--provenance=false", "--sbom=false", "--output", "type=oci,dest=" + str(dest)]
    if dockerfile:
        command.extend(["-f", dockerfile])
    subprocess.run([*command, "-"], stdin=context, check=True)


def git(*args):
    return subprocess.check_output(["git", *args], cwd=ROOT).decode().strip()


def check_rendered_chart(tgz, items):
    rendered = subprocess.check_output(["helm", "template", "qzt", str(tgz), "--is-upgrade",
                                        "--set", "global.imageRegistry=registry.invalid"], text=True)
    workloads = [doc for doc in yaml.safe_load_all(rendered)
                 if doc and doc["kind"] in ("Deployment", "StatefulSet", "Job")]
    backups = [doc for doc in workloads if doc["kind"] == "Job" and doc["metadata"]["name"] == "qzt-upgrade-backup"]
    check(len(backups) == 1, "升级备份 Job 缺失或重复")
    check(backups[0]["spec"]["template"]["spec"].get("imagePullSecrets") == [{"name": "vasi-registry-pull"}],
          "升级备份 Job 必须引用 vasi-registry-pull 拉取镜像")
    refs = {c["image"] for doc in workloads
            for kind in ("containers", "initContainers") for c in doc["spec"]["template"]["spec"].get(kind, [])}
    check(refs == {"registry.invalid/" + i["repository"] + "@" + i["digest"] for i in items}, "渲染镜像不一致")


def build(args):
    commit = git("rev-parse", "--verify", "--end-of-options", args.ref + "^{commit}")
    version = args.version
    check(re.fullmatch(VERSION, version) and len(version) <= 100, "请输入 Helm 版本，如 0.6.10")
    args.output.mkdir(parents=True, exist_ok=True)
    name = f"qzt-{version}-linux-{args.arch}.tar.gz"
    final = args.output / name
    sidecar = args.output / (name + ".sha256")
    check(not final.exists() and not sidecar.exists(), "输出已存在，请更换目录或版本")
    with tempfile.TemporaryDirectory(dir=args.output) as work:
        folder = Path(work).resolve()
        source = folder / "context.tar"
        chart = folder / "chart"
        with source.open("wb") as stream:
            subprocess.run(["git", "archive", commit, "LICENSE", "qzt-go-admin", "qzt-go-server", DEPLOY],
                           cwd=ROOT, stdout=stream, check=True)
        with tarfile.open(source) as archive:
            for member in archive:
                if member.name.startswith(DEPLOY + "/chart/") and member.isfile():
                    relative = Path(member.name).relative_to(DEPLOY + "/chart")
                    if relative.name not in ("Chart.yaml", "values.yaml", "values.schema.json") and relative.parts[0] != "templates":
                        continue
                    path = chart / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_bytes(archive.extractfile(member).read())
        values = yaml.safe_load((chart / "values.yaml").read_text())
        check(set(values["images"]) == set(REPOS), "请核对 Chart 镜像角色")
        items = []
        for role, repo in REPOS.items():
            image = folder / (role + ".oci.tar")
            check(values["images"][role]["repository"] == repo, "仓库不匹配 " + role)
            if role == "app":
                with source.open("rb") as context:
                    export_image(image, args.arch, context, DEPLOY + "/Dockerfile")
            else:
                tag, digest = LOCK[role]
                check(values["images"][role]["tag"] == tag, "请更新依赖锁 " + role)
                with tempfile.TemporaryFile() as context:
                    context.write(f"FROM docker.io/{repo}:{tag}@{digest}\n".encode())
                    context.seek(0)
                    export_image(image, args.arch, context)
            item = image_item(image, role, inspect_image(image, args.arch))
            items.append(item)
            values["images"][role] = binding(item)
        (chart / "values.yaml").write_text(yaml.safe_dump(values, sort_keys=False))
        subprocess.run(["helm", "lint", str(chart)], check=True)
        subprocess.run(["helm", "package", str(chart), "--destination", str(folder),
                        "--version", version, "--app-version", version], check=True)
        tgz = folder / "qzt.tgz"
        (folder / f"qzt-{version}.tgz").rename(tgz)
        check_rendered_chart(tgz, items)
        metadata = folder / "source.json"
        metadata.write_text(json.dumps(dict(commit=commit, version=version, platform="linux/" + args.arch,
                                            dependencies=LOCK), indent=2))
        index = index_for(tgz, version, items, metadata)
        (folder / "vasi-package.json").write_text(json.dumps(index, indent=2))
        package = folder / name
        with tarfile.open(package, "w:gz", compresslevel=1) as archive:
            for filename in ["vasi-package.json", *[r["file"] for r in index["items"] + index["files"]]]:
                archive.add(folder / filename, arcname=filename)
        (folder / sidecar.name).write_text(f"{sha(package)}  {name}\n")
        verify(package, args.arch)
        os.link(package, final)
        os.link(folder / sidecar.name, sidecar)
        print(final)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    create = commands.add_parser("build")
    create.add_argument("--version", required=True)
    create.add_argument("--ref", default="HEAD")
    create.add_argument("--output", type=Path, default=ROOT / ".oa.local" / "packages")
    validate = commands.add_parser("verify")
    validate.add_argument("package", type=Path)
    for command in (create, validate):
        command.add_argument("--arch", choices=ARCHES, default="arm64")
    args = parser.parse_args()
    try:
        if args.command == "build":
            build(args)
        else:
            verify(args.package, args.arch)
    except (OSError, ValueError, KeyError, tarfile.TarError, yaml.YAMLError, subprocess.CalledProcessError) as error:
        parser.exit(1, f"失败 {error}\n")
