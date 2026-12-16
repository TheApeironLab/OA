# 智栖 OA 发布操作手册

适用于已有的 `qzt/qzt` 升级。站点为 https://vasi.zhiqi.apeironlab.cn ，业务入口为 https://oa.zhiqi.apeironlab.cn 。首次安装、切换站点或更换备份目标时，先核对[部署配置](../../deploy/apeiron/README.md)。每次按授权选择阶段。只查状态时跳到第 4 节。

## 1. 准备版本和 PR

- 核对远端 TheApeironLab/OA、工作区及相对 main 的差异。保留开发分支和未提交修改，必要时用独立 worktree。先查现有 PR 和 `vasi app charts`，已导入的版本不可覆盖。
- 同步 `deploy/apeiron/chart/Chart.yaml` 的 version 与 appVersion、values.yaml 的 images.app.tag 和打包示例。保留历史版本说明和 MySQL、Redis 的锁定摘要。
- 运行 `git diff --check`、`helm lint deploy/apeiron/chart` 和 `helm template qzt deploy/apeiron/chart -n qzt --is-upgrade`。备份逻辑有改动时，在 qzt-go-server 下运行 `go test ./cmd/upgrade-backup`、`go vet ./cmd/upgrade-backup`。
- 分别按授权提交、推送、创建面向 main 的 PR。用 `gh pr view "$pr" --json state,baseRefName,headRefOid,statusCheckRollup,mergeStateStatus,reviewDecision` 核对。merge_title 使用中文。本站已有 Go、管理端、H5、CMS 和文档检查，以当前工作流为准。空列表、缺项或排队中都不能判通过。按约定间隔巡检。仅在明确授权、检查全通过、无阻塞且提交未变时，用 `gh pr merge "$pr" --merge --match-head-commit "$head" --subject "$merge_title"` 合并。否则等待合并。确认 MERGED 并读取 mergeCommit.oid。

## 2. 从指定提交构建和传输

在已检出目标提交的干净工作树中，按[离线包说明](README.md)准备 Python 环境和 Docker Buildx。以下命令在仓库根目录用 Bash 执行，预先设置已核对的完整 `merge_sha`。若 main 已前进，核对是否仍应发布该提交，避免把新变动带进包或降级。

```bash
set -eu
git fetch origin main
git merge-base --is-ancestor "$merge_sha" origin/main
test "$(git rev-parse HEAD)" = "$merge_sha"
test -z "$(git status --porcelain)"
version=$(python - <<'PY'
from pathlib import Path
import yaml
root = Path("deploy/apeiron/chart")
chart = yaml.safe_load((root / "Chart.yaml").read_text())
values = yaml.safe_load((root / "values.yaml").read_text())
if chart["name"] != "qzt" or not chart["version"] == chart["appVersion"] == values["images"]["app"]["tag"]:
    raise SystemExit("请核对应用名和版本")
print(chart["version"])
PY
)
archive=".oa.local/packages/qzt-$version-linux-arm64.tar.gz"
python release/vasi/package.py build --ref "$merge_sha" --version "$version" --arch arm64
python release/vasi/package.py verify "$archive" --arch arm64
shasum -a 256 "$archive"
```

已有同名包时先 verify 并比对输出中的 SHA、架构和版本。只复用来源一致且摘要可信的产物。用已核验主机指纹的 SSH 连接 DGX，优先复用现有登录方式。远端 `umask 077`，用 `mktemp -d "$HOME/qzt-$version-release.XXXXXXXX"` 新建目录。只传发布包和校验文件，或基于已验证旧包在新目录增量重建。用本地记录的整包摘要比对远端 `sha256sum`，不一致就停止。凭据不写入发布记录、命令参数、日志或 Git。

## 3. 分两次确认

在 DGX 本次私有目录执行。检查 `vasi --version` 及 `vasi app --help`，优先使用站点安装的 CLI。沿用已核实的站点登录文件和 CA。智栖曾使用 `VASI_AUTH_FILE=$HOME/.config/vasi/zhiqi-auth.json` 和 `SSL_CERT_FILE=/etc/caddy/zhiqi-host-ca.pem`。不要打印文件内容。登录失效时优先用同一 CLI 的 auth login 恢复并核对身份。浏览器回调如需 SSH 转发，仅临时转发当前回环端口，完成后关闭。

预先设置 `version` 和从本地取得的 `sha`。确认当前站点和发布实例，核对 SSO、持久卷和现有参数。示例沿用已有配置，需要覆盖时只使用已审核的公开 values。下列命令分段执行。

```bash
set -eu
umask 077
site=https://vasi.zhiqi.apeironlab.cn
archive="$PWD/qzt-$version-linux-arm64.tar.gz"
vasi auth status --site-url "$site"
vasi app deployments --site-url "$site" --json > snapshot.json
printf '%s  %s\n' "$sha" "$archive" | sha256sum -c -
```

快照 stale、refreshing 或列表为空时重新读取。首次预览才创建 UUID。续接时读取原 request-id，保留原路径、CLI 登录文件、包及本地传输记录，先查原任务。

```bash
test ! -e request-id
cat /proc/sys/kernel/random/uuid > request-id
id=$(cat request-id)
vasi app upgrade --site-url "$site" --application qzt --release qzt/qzt \
  --package "$archive" --sha256 "$sha" --request-id "$id" --json > material.json
```

**材料导入**。核对 prepared、目标、版本、arm64、整包摘要、Chart 坐标和各镜像的新增或复用情况。仅在授权导入后，将 `material_id` 设为 material.json 的顶层 previewId，执行一次。轮询只重复第二条命令。

```bash
vasi app apply --site-url "$site" --request-id "$id" --preview-id "$material_id" --yes --json > import.json
vasi app task "$id" --site-url "$site" --json > current.json
```

**正式升级**。等到 awaiting-deployment 且 verification.hosted 为 passed，保存本次完整任务为 reviewed.json，不要覆盖。检查 deploymentPreview.plan 的 scope 仅含 qzt/qzt，核对目标版本、候选修订、镜像、配置差异和数据库迁移。比对真实 Helm 修订和在线镜像，fromVersion 可能仅反映平台声明的基准。确认保留 PVC、Secret、Namespace，登录配置无意外变化，升级前备份开启，s3.bucket/v1 绑定到 qzt-backup，独立读写、保留桶。配置缺失或范围异常时先排查。

```bash
test ! -e reviewed.json
cp current.json reviewed.json
```

展示本次预览和风险，取得明确部署确认。重新用 `vasi app task "$id" --site-url "$site" --json > fresh.json` 查询同一 UUID，比对完整 deploymentPreview、deploymentId、包摘要、状态和计划。预览变化或过期需要重新核对并确认。仅用本次确认的 **deploymentPreview.id** 作为 deployment_preview_id，沿用材料请求 UUID。下列命令会修改生产环境，执行一次。

```bash
vasi app apply --site-url "$site" --request-id "$id" --preview-id "$deployment_preview_id" --yes --json > deployment-receipt.json
```

## 4. 查询和验收

用材料请求 UUID 和回执的 deploymentId 分别查询。确认实际发布实例，查看当前 Job 和 Pod 创建时间、镜像摘要，避免误读上一轮日志。把本轮 Pod 名赋给 backup_pod。

```bash
vasi app task "$id" --site-url "$site" --json > package-status.json
vasi app task "$deployment_id" --site-url "$site" --json > deployment-status.json
vasi workloads --site-url "$site" --json > workloads.json
vasi logs "qzt/$backup_pod" --container dump --tail 30 --site-url "$site"
vasi logs "qzt/$backup_pod" --container upload --tail 30 --site-url "$site"
```

- 核对 dump 和 upload 均 Completed，Job succeeded。检查私有桶匿名读取拒绝、数据库和附件回读、最终 Backup verified 路径及 SHA256。只记录脱敏结果。独立读桶和恢复演练须单独验证并说明。备份失败不绕过。
- 比对目标 Helm 版本、修订、deployed、实际 API 与 Web 镜像摘要、迁移任务、MySQL 和 Redis 就绪。验证 /healthz、/dashboard 和 /login 的响应，/prod-api/system/auth/vasi/config 已启用，/prod-api/system/auth/vasi/start 跳转到智栖 IAM。不要记录授权链接或 Cookie。跳转成功仅证明入口可用。登录后业务验收另见[上线配置核对单](../../deploy/apeiron/production-checklist.md)。
- 轮询到终态再报告。区分备份完成、应用上线、平台验收和用户登录实测。交接记录包含提交、版本、包 SHA256、请求 UUID、部署 ID、备份清单摘要、未完成项。

## 5. 异常处理

| 现象 | 核对与处理 |
|---|---|
| WRITE_OUTCOME_UNKNOWN 或断线 | 先查原请求和部署 ID。已排队或运行时继续观察。只有原材料任务仍为 transferring、原预览有效且可续传时，才按授权使用原材料 ID 和 UUID 显式续传，可降低到 --concurrency 1。重复失败先诊断，禁止循环重放部署。 |
| 409 | 区分材料任务上限和活动执行器。用 app tasks --json 沿 nextCursor 分页，按 ID 去重核对原部署。transferring 不能直接计作执行器。只处理授权范围内的旧任务，不动其他项目。 |
| 预览过期 | 已导入后按 app plan 的当前帮助刷新部署预览。材料预览过期时先检查原任务，取消旧任务需确认，另建材料请求后重新核对。 |
| 镜像拉取或数据库失败 | 核对 vasi-registry-pull 和备份 Pod 标签、同实例 MySQL 入站策略及 3306。连接首次被拒绝后可能自行恢复，查看 dump 终态。 |
| 上传配置校验失败 | 对照 [S3 字段映射](../../deploy/apeiron/README.md)。0.6.4 仅对指定 SeaweedFS 集群地址允许 HTTP，其他地址要求 HTTPS。不要输出密钥或关闭 TLS 校验。 |
| needs-review | 用 vasi app inspect 加部署 ID 获取新鲜证据，检查是否有残留执行、Helm 和工作负载。经明确授权并确认执行停止后，按 app reconcile --help 用本次 inspection ID 和真实结果复核。验收未通过不能记成功，不能为解锁把已上线版本直接标为失败。 |
| 0.6.4 验收案例 | Helm 已部署，健康检查正常，Vasi 等待就绪超时。曾发现旧 Evicted Pod，因果关系尚未证实。重新查本次现场，检查所有归属资源。无集群上下文时联系管理员。清理前核对命名空间、Pod 名称、UID、状态及授权，清理后重查验收，避免误删运行实例。 |
