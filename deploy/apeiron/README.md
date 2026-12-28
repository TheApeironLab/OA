# OA 接入 Apeiron

构建和校验 Vasi 应用包见[离线打包说明](../../release/vasi/README.md)。人员权限与审批流程见[上线配置核对单](production-checklist.md)。

这是基于 QZT 提交 `ba83004acd389ad2181c3a5e57d68051e40bfdfc` 的 MIT 试点。构建镜像时保留根目录许可证。桌面网页和 MCP 使用同一地址，Apeiron 可用 Vasi 应用目录打开 QZT，并通过个人的自定义 MCP 连接器办理报销、请款和用章。

## 升级前自动备份

从 0.6.1 起，Chart 默认启用 `upgradeBackup.enabled`。首次安装不执行备份。升级时 Helm 先运行 `pre-upgrade` Job，成功后才更新工作负载和执行新版迁移。已导入的 0.6.0 包不含此任务，需使用新包重新预览。

从 0.6.2 起，备份 Job 通过 `imagePullSecrets` 显式引用同一命名空间的 `vasi-registry-pull`，用于拉取数据库和上传容器镜像。直接使用 Helm 时可按环境替换该列表，公开仓库可设为 `[]`。备份桶的访问凭据单独配置。

从 0.6.3 起，启用备份时，常规网络策略允许同一命名空间、同一发布实例的备份 Pod 访问 MySQL 的 TCP 3306 端口。为兼容尚未安装该策略的旧版本，升级前还会先创建相同范围的临时策略。备份容器使用应用账号连接 `qztgo` 执行 `SELECT 1`，最多尝试 15 次，每次连接超时 4 秒，失败后间隔 2 秒。持续失败会中止升级。数据库导出只执行一次。

### 备份桶配置

Chart 默认通过 `vasi.consumes.objectStorage` 申请独立的可读写桶，并指定保留策略 `retain`。在部署预览中核对 `s3.bucket/v1` 和目标 Secret `qzt-backup`。站点需提供 `s3-provider`，由 Vasi 在执行升级任务前向 OA 命名空间交付凭据。只有备份上传容器引用该 Secret。不要将凭据写入 values、代码或发布包。

| Secret 字段 | 要求 |
| --- | --- |
| `S3_ENDPOINT` | 默认使用 HTTPS，仅含协议、主机和可选端口。自 0.6.4 起，仅允许 Vasi 集群内地址 `http://seaweedfs-s3.seaweedfs.svc.cluster.local:8333` 使用明文 HTTP。服务端需支持路径式访问 |
| `S3_BUCKET` | 独立私有备份桶，建议与业务卷分开存储 |
| `AWS_ACCESS_KEY_ID`、`AWS_SECRET_ACCESS_KEY` | 由 Job 分别映射为 `S3_ACCESS_KEY_ID`、`S3_SECRET_ACCESS_KEY` |
| `S3_REGION` | 可选，默认 `us-east-1` |

直接使用 Helm 并沿用手动配置的 Secret 时，传入 `--set vasi.consumes.objectStorage=null --set upgradeBackup.destinationSecret=qzt-backup`，凭证字段沿用 `S3_ACCESS_KEY_ID` 和 `S3_SECRET_ACCESS_KEY`。关闭 `upgradeBackup.enabled` 只停用备份任务，保留 Vasi 存储声明。

私有 CA 通过 `upgradeBackup.caConfigMap` 指向同命名空间中含 `ca.crt` 的 ConfigMap。确保 Pod 能连接存储端点。默认 Job 限时 900 秒，实际也受 Helm 和站点超时约束。节点需有容纳 SQL 原文件、压缩文件和附件归档的临时空间。附件卷使用 ReadWriteOnce 时要允许同节点挂载。

### 验收与恢复

- Job 使用现有应用账号导出 `qztgo`，只读挂载附件卷。数据库快照与附件归档依次生成，跨两者没有原子快照，建议在低峰期暂停业务写入。
- 上传前，在两个实际文件路径写入随机探针并回读。匿名读取必须返回 HTTP 403 和 S3 `AccessDenied`。任务随后上传并逐一回读核对字节数和 SHA256，最后写入并核验 `complete.json`。缺少凭据、导出失败、权限异常、摘要错误或超时都会阻止升级。
- 在 Vasi 查看 `qzt-upgrade-backup` 的 `upload` 容器日志，记录成功日志中的清单路径和 SHA256。目录为 `upgrade-backups/<命名空间>/<release>/<随机编号>/`。不要使用缺少成功记录或校验不符的备份。由存储管理员设置保留策略。
- 恢复演练在隔离环境进行。先用成功日志核验清单，再按清单核验两个文件的大小和 SHA256。将 `qztgo.sql.gz` 解压导入空的兼容 MySQL 实例，将 `storage.tar.gz` 解压到空附件卷根目录，使用升级前的应用版本和对应站点配置验证审批单及附件。清单的 `targetVersion` 是目标版本。备份不含 Secret、SSO 配置和 Redis 缓存。

## 部署参数

用 Vasi 的应用包预览安装到独立的 `qzt/qzt` release，分类选 `application`，智栖站点使用 `oa.zhiqi.apeironlab.cn`。设置 `apeironOrigin` 为站点的 Apeiron HTTPS origin，并使用能维持数据的默认 StorageClass。应用 Ingress 使用站点分配的 TLS Secret。独立 Helm 安装也支持直接提供 `publicUrl` 及 `ingress.enabled/host/tlsSecret`。站点需验证浏览器和 Apeiron Agent 沙箱都能连接 QZT 的 HTTPS 入口。

在 QZT 命名空间私下提供 `existingSecret`（默认 `qzt-pilot`）。它包含 `admin-bcrypt`（新选的管理员密码的 bcrypt 哈希，cost 12–16）、`mysql-password`、`mysql-root-password`、`redis-password` 和 `jwt-secret`。每个密钥独立生成，建议使用 64 个随机十六进制字符。凭据保持在 Secret 中，安装包和 values 均不包含密钥。数据库和文件使用独立 PVC。初次初始化移除样例账号、禁用演示模式与样例任务，审批模板默认停用。首次登录后在审批中心选择报销模板，配置真实审批人，再启用。数据库初始化只在空卷时执行，旧卷保留原账号、配置及单据。

从 `0.1.0` 升级时，可在现有 QZT 数据库执行 `repair-seed-utf8.sql` 修正两个初始中文值。脚本按字节匹配旧版写入的值，可以重复执行。

## Vasi 统一登录

在与 Vasi 相同的 Keycloak realm 创建专用的机密 OIDC 客户端。启用授权码流程并要求 S256 PKCE，回调 URL 填写 OA 的公开 HTTPS origin 加 `/prod-api/system/auth/vasi/callback`。将成员 realm 角色（默认 `qzt-user`）加入客户端作用域，并配置 realm 角色映射器，把角色写入 ID token 的 `realm_access.roles`。通过 Keycloak 给所需成员分配该角色。

在 OA 命名空间创建 Secret，把客户端密钥存到 `client-secret`。设置 Chart 的 `sso.enabled`、`sso.issuer`、`sso.clientId`、`sso.memberRole` 和 `sso.existingSecret`。IAM 的集群内入口若使用站点的私有 CA，还需将 CA 公共证书存入 OA 命名空间中 ConfigMap 的 `ca.crt`，并设置 `sso.caConfigMap`。智栖使用 `vasi-qzt-qzt` 客户端与 `qzt-vasi-oidc` Secret。

目录同步关闭时，具有成员角色的用户首次登录会获得独立的 OA 普通员工账号，后续按 OIDC issuer 与 subject 识别同一个账号。已有 Vasi 浏览器会话可直接用于登录。Apeiron 内嵌的 OA 在新窗口完成认证，再返回内嵌工作台。已签发的 OA 会话最多有效一小时，重新登录时会检查成员角色。OA 管理员可以禁用对应的员工账号以撤销其 OA 会话。本地 OA 管理员仍可用密码登录。

### 登录前同步 OA 成员

在 Vasi 的 `iam.apps` 列表中保留现有应用并加入 OA（已有同一条目时沿用）：

```yaml
- id: qzt
  release: qzt
  name: OA
  member_role: qzt-user
```

在 Vasi 成员的「应用访问」中给需要使用 OA 的人分配 OA 权限。为 OA 配置独立 Keycloak 机密 service-account client，仅授予目录读取权限 `view-users` 和 `query-users`，并将这两个角色加入该客户端的作用域。在 Vasi 的 master realm 中，这两项属于 `master-realm` 客户端。使用已授权的管理流程把 `issuer`、`client-id`、`client-secret` 写入 OA 命名空间的独立 Kubernetes Secret。issuer 须与登录 issuer 相同，目录和浏览器登录使用各自的客户端。

保留已有 `sso` 配置，在其下启用 `directory`：

```yaml
sso:
  directory:
    enabled: true
    tenant: "<Vasi 本站租户别名>"
    existingSecret: "<只读目录 Secret 名称>"
    interval: 5m
```

API 启动时执行第一次同步，之后每隔配置的时间刷新。同步按站点租户、有效成员角色及账号启用状态建立 OA 普通员工账号，身份键沿用登录时的 issuer 与 subject。首次完整扫描完成后，本轮成员可以登录和建档；已有 OA 的本地停用标记、员工档案及人工分配的权限会保留。移除应用授权或迁出租户的成员在下次完整同步后失去 OA 访问，员工档案和历史业务单保留。目录或数据库失败时，OA 继续使用上次完整快照。同步结果或失败信息记录在 API 容器日志。配置项与员工建档互相独立，首次同步无需员工先登录。

在人事管理的「组织架构 → 员工管理 → 待建档 Vasi 成员」中，按姓名或 Vasi 用户名找到员工。可新建档案或关联已有档案，在同一表单选择部门、岗位和直属主管。流程设计器选择「直属上级」时使用员工的直属主管，选择「部门负责人」时使用部门档案中的负责人。调岗后，已关联账号的部门随员工档案更新。

## AI 接入

每个试点成员用自己的 QZT 账号生成 API Key，在 Apeiron 的「集成 → 自定义 MCP」选择 HTTP，填入 QZT 的 `/mcp` URL，并增加 `Authorization: Bearer <个人 API Key>`。工具集选择「OA 办公」和「审批中心」。员工可以通过个人密钥保存草稿、上传私有材料、预览审批人、提交和查进度。审批人可以读取本次送审快照、处理自己的待办。出纳和保管人在网页办理付款登记和实际用印确认。

建议先用试点账号对 AI 说「建一张 128 元的交通费报销单，提交前让我看一下」。再用实际审批人账号查看待办并确认审批。只有该账号的密钥才能处理分配给它的任务。

## 0.4.0 业务配置

本次上线请按 [OA 上线配置核对单](production-checklist.md) 核对人员、审批开关和验收结果。下方为首期模板说明。

升级时应用会先在现有数据库执行增量迁移。迁移记录见 `oa_schema_migration`。生产配置保存在本站数据库中，流程设计每次保存会产生一个新版本。

1. 在组织管理中为试点员工设置部门和部门负责人。给实际出纳额外分配「OA 出纳」角色，给维护印章台账的人员额外分配「印章台账管理员」。为公章指定实际保管人。
2. 在报销、请款、用章页面的审批设置中载入首期模板，用「设计流程」给各岗位指定人员。请款和退回重付分别配置，普通请款的两级模板须分别指定财务复核和总经理，旧五级模板须分别指定财务总监和总经理。员工可在提交前查看实际审批路径。
3. 按业务逐条启用。需要暂停受理时关闭对应流程。已提交单据按所属审批版本处理。

首期报销支持办公用品、通讯、市内交通。普通请款支持单笔 500 万元以内（含）的非关联采购或服务；更高金额和专项支出沿用现行流程。网银制单退回和收款账户变更会关联原单重审。普通非合同文件和合同文件均可申请使用公章，沿用同一用印审批流程，记录审批版本、保管人、实际份数和办理时间。

## 本地验收和构建

日常调试可使用 [本地 OA 和 Keycloak 开发环境](local-dev.md)。下方的集群验收脚本会创建数据并修改审批流，请在独立的一次性环境中执行。

从 QZT 根目录执行 `docker buildx build --load -t qzt-apeiron:local -f deploy/apeiron/Dockerfile .`，以独立测试命名空间安装 Chart，覆盖 `images.app.repository=qzt-apeiron` 和 `images.app.tag=local`。将 Service 的 8080 端口转发到本地 18089。在一次性环境中将测试管理员密码放入 `QZT_ADMIN_PASSWORD`，运行 `python3 deploy/apeiron/smoke.py`。脚本创建临时员工、两名审批人和出纳，配置四条审批链，交叉验证 HTTP 与 MCP 的三种业务流程及两种请款退回情形。

用于 Vasi 的应用包包含三个镜像（应用、MySQL、Redis）和 Helm Chart。集群部署应走 Vasi 的材料预览与部署预览。
