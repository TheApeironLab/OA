# OA 接入 Apeiron

这是基于 QZT 提交 `ba83004acd389ad2181c3a5e57d68051e40bfdfc` 的 MIT 试点。构建镜像时保留根目录许可证。桌面网页和 MCP 使用同一地址，Apeiron 可从 Vasi 应用目录打开 OA，通过随包提供的命令行办理报销、请款和用章。

## 部署参数

用 Vasi 的应用包预览安装到独立的 `qzt/qzt` release，分类选 `application`，智栖站点使用 `oa.zhiqi.apeironlab.cn`。设置 `apeironOrigin` 为站点的 Apeiron HTTPS origin，并使用能维持数据的默认 StorageClass。应用 Ingress 使用站点分配的 TLS Secret。独立 Helm 安装也支持直接提供 `publicUrl` 及 `ingress.enabled/host/tlsSecret`。站点需验证浏览器和 Apeiron Agent 沙箱都能连接 QZT 的 HTTPS 入口。

在 QZT 命名空间私下提供 `existingSecret`（默认 `qzt-pilot`）。它包含 `admin-bcrypt`（新选的管理员密码的 bcrypt 哈希，cost 12–16）、`mysql-password`、`mysql-root-password`、`redis-password` 和 `jwt-secret`。每个密钥独立生成，建议使用 64 个随机十六进制字符。凭据保持在 Secret 中，安装包和 values 均不包含密钥。数据库和文件使用独立 PVC。初次初始化移除样例账号、禁用演示模式与样例任务，审批模板默认停用。首次登录后在审批中心选择报销模板，配置真实审批人，再启用。数据库初始化只在空卷时执行，旧卷保留原账号、配置及单据。

从 `0.1.0` 升级时，可在现有 QZT 数据库执行 `repair-seed-utf8.sql` 修正两个初始中文值。脚本按字节匹配旧版写入的值，可以重复执行。

## 0.6.0 通过 Vasi 应用包接入

1. 使用本目录 Dockerfile 构建应用镜像，检查非特权用户可以从 `/app/bin` 复制并运行 `oa`。将镜像和 Chart 一起制成完整应用包，锁定各镜像摘要。不要把带 CLI 声明的 Chart 配到没有 CLI 的旧镜像上，以免阻塞沙箱初始化。
2. 在 Vasi 中预览导入，检查 `vasi.apeiron` 和 `files/apeiron-app.json`。已有手工配置的站点先核对 `iam.apps`、`qzt-user` 成员角色及 OIDC 客户端的归属。遇到同名未托管资源时暂停迁移，核对绑定、备份配置并协调所有权。保留现有 issuer、员工映射和业务卷，不要直接删除或覆盖 IAM 资源。
3. 由站点管理员批准统一登录并同步 Apeiron 目录。Vasi 注入 `auth.mode=oidc`、`auth.oidc`、`caConfigMap`、镜像拉取凭据和 `auth.embedAllowedOrigins`、`auth.embedAppId`、`auth.bearerClientIds`。目录同步仍使用单独的只读凭据，两处 tenant 必须一致。托管模式读取顶层 roles 和 tenant。只接受指定 broker 面向本站应用签发、有效期不超过 300 秒的访问令牌。OA 仍检查员工状态、角色及数据范围。
4. 确认 `/prod-api/system/auth/vasi/config` 返回 `data.cli_enabled=true`。本机运行 `oa login`、`oa tools` 和 `oa logout`。在 Apeiron 新建 OA 会话，确认嵌入页账号与当前用户一致，运行 `oa approval todo --page-size 5`。平台注入地址与令牌文件，CLI 直连 OA 的 `/mcp`，使用此方式无需另外配置 MCP 连接器。

嵌入页通过 `/auth/apeiron` 启动，校验父页面来源和预期身份，在内存中独立保存网页会话。单独的本机 CLI 会话有效 15 分钟，使用一次性授权码和 PKCE 兑换。两者均沿用 OA 的员工身份映射。

## 早期站点手工配置的 Vasi 统一登录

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

## OA 命令行

在仓库根目录运行 `cargo install --locked --path cli` 安装 [Rust CLI](../../cli/README.md)。设置 `OA_URL` 后运行 `oa login`，在浏览器确认 Vasi 登录。Apeiron Agent 可直接使用注入的短期应用令牌。旧站点仍支持个人 API Key。用 `oa expense list` 查询报销单、用 `oa approval todo` 查看待办，也可办理请款和用章申请。

## 可选的个人 MCP 连接器

每个试点成员用自己的 QZT 账号生成 API Key，在 Apeiron 的「集成 → 自定义 MCP」选择 HTTP，填入 QZT 的 `/mcp` URL，并增加 `Authorization: Bearer <个人 API Key>`。工具集选择「OA 办公」和「审批中心」。员工可以通过个人密钥保存草稿、上传私有材料、预览审批人、提交和查进度。审批人可以读取本次送审快照、处理自己的待办。出纳和保管人在网页办理付款登记和实际用印确认。

建议先用试点账号对 AI 说「建一张 128 元的交通费报销单，提交前让我看一下」。再用实际审批人账号查看待办并确认审批。审批人只能处理分配给自己的任务。

## 0.4.0 业务配置

升级时应用会先在现有数据库执行增量迁移。迁移记录见 `oa_schema_migration`。生产配置保存在本站数据库中，流程设计每次保存会产生一个新版本。

1. 在组织管理中为试点员工设置部门和部门负责人。给实际出纳额外分配「OA 出纳」角色，给维护印章台账的人员额外分配「印章台账管理员」。为公章指定实际保管人。
2. 在报销、请款、用章页面的审批设置中载入首期模板，用「设计流程」给各岗位指定人员。请款和退回重付分别配置，普通请款的财务总监与总经理需要分别指定。员工可在提交前查看实际审批路径。
3. 按业务逐条启用。需要暂停受理时关闭对应流程。已提交单据按所属审批版本处理。

首期报销支持办公用品、通讯、市内交通。普通请款支持单笔 500 万元以内（含）的非关联采购或服务；更高金额和专项支出沿用现行流程。网银制单退回和收款账户变更会关联原单重审。用章受理普通非合同公章，记录审批版本、保管人、实际份数和办理时间。

## 本地验收和构建

日常调试可使用 [本地 OA 和 Keycloak 开发环境](local-dev.md)。下方的集群验收脚本会创建数据并修改审批流，请在独立的一次性环境中执行。

从 QZT 根目录执行 `docker buildx build --load -t qzt-apeiron:local -f deploy/apeiron/Dockerfile .`，以独立测试命名空间安装 Chart，覆盖 `images.app.repository=qzt-apeiron` 和 `images.app.tag=local`。将 Service 的 8080 端口转发到本地 18089。在一次性环境中将测试管理员密码放入 `QZT_ADMIN_PASSWORD`，运行 `python3 deploy/apeiron/smoke.py`。脚本创建临时员工、两名审批人和出纳，配置四条审批链，交叉验证 HTTP 与 MCP 的三种业务流程及两种请款退回情形。

用于 Vasi 的应用包包含三个镜像（应用、MySQL、Redis）和 Helm Chart。集群部署应走 Vasi 的材料预览与部署预览。
