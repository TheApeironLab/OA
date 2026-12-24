# OA 离线应用包

应用和 Chart 均使用 `qzt`。每个版本只给一个目标架构使用，避免同一站点的 Chart 坐标冲突。智栖 DGX 选 `arm64`。正式发布使用合并后的提交 SHA 和未占用的版本号。

0.6.1 开始，默认向 Vasi 申请[私有备份桶](../../deploy/apeiron/README.md#升级前自动备份)，部署预览需核对 `s3.bucket/v1` 绑定及交付目标 `qzt-backup`。确认部署后 Helm 自动执行备份，导入材料和生成预览均不会触发备份。

从版本准备到部署验收，参见[智栖 OA 发布操作手册](operations.md)。其中包含材料导入、部署确认和失败任务的处理步骤。

## 本地构建

需要 Git、Python 3.9+、Helm 和支持 OCI 导出的 Docker Buildx。跨架构执行 nginx 构建步骤需要模拟器或对应架构的构建节点。构建需要联网下载基础镜像和依赖。以下命令在仓库根目录执行，版本仅作示例。

```sh
python3 -m venv .oa.local/vasi-env
source .oa.local/vasi-env/bin/activate
python -m pip install -r release/vasi/requirements.txt
python release/vasi/package.py build --ref "$(git rev-parse HEAD)" --version 0.6.10 --arch arm64
```

工具从指定提交提取 OA 前后端、部署目录和许可证。未提交的业务代码、本地数据库和开发环境配置不会进入构建上下文。打包脚本自身取自当前工作区，发布时应检出目标提交。MySQL 和 Redis 使用脚本中固定的多架构索引摘要，升级时同步核对 Chart 标签与 `LOCK`。应用基础镜像仍沿用 Dockerfile 的标签，重新构建可能产生不同摘要。

默认输出到 `.oa.local/packages/`，可用 `--output` 指定目录。已有同名文件会阻止构建。输出包括 `.tar.gz` 和同名 `.sha256` 文件。包内有 `vasi-package.json`、`source.json`、`qzt.tgz` 和三个单架构 OCI 归档。打包时检查 Helm 升级渲染、备份 Job 对 `vasi-registry-pull` 的引用和镜像摘要，源 Chart 保持不变。

## 离线校验与上线

从可信来源取得校验文件，将其与包放在同一目录并保留原文件名。离线校验只需要安装了上述依赖的 Python 环境和足够的临时空间。

```sh
python release/vasi/package.py verify .oa.local/packages/qzt-0.6.10-linux-arm64.tar.gz --arch arm64
```

校验覆盖外部 SHA256、包内文件清单、Chart 版本与镜像绑定、OCI 架构、各层内容与顺序。校验文件用于检查传输完整性，不能证明发布者身份。

也可在 GitHub Actions 手动运行 **OA Vasi package**，选定分支或标签、版本号和架构。下载产物后先解开 GitHub 的 ZIP，再校验里面的应用包。工作流仅保存构建产物 7 天，不连接生产集群。

上线时先备份数据库、文件和当前发布配置，核对 [部署参数](../../deploy/apeiron/README.md)。在 Vasi 预览材料并确认导入，再单独预览部署，核对镜像、已有 PVC、Secret、SSO 和迁移影响后确认升级。升级后验证登录和健康检查，并按[上线配置核对单](../../deploy/apeiron/production-checklist.md)核对人员角色、审批模板与开关。打包不会同步本地业务数据。
