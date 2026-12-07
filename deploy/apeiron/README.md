# 行简 OA 接入 Apeiron

这是基于 QZT 提交 `ba83004acd389ad2181c3a5e57d68051e40bfdfc` 的 MIT 试点。构建镜像时保留根目录许可证。桌面网页和 MCP 使用同一地址，Apeiron 可用 Vasi 应用目录打开 QZT，并通过个人的自定义 MCP 连接器调用报销流程。

## 部署参数

用 Vasi 的应用包预览安装到独立的 `qzt/qzt` release，分类选 `application`，智栖站点使用 `oa.zhiqi.apeironlab.cn`。设置 `apeironOrigin` 为站点的 Apeiron HTTPS origin，并使用能维持数据的默认 StorageClass。应用 Ingress 使用站点分配的 TLS Secret。独立 Helm 安装也支持直接提供 `publicUrl` 及 `ingress.enabled/host/tlsSecret`。站点需验证浏览器和 Apeiron Agent 沙箱都能连接 QZT 的 HTTPS 入口。

在 QZT 命名空间私下提供 `existingSecret`（默认 `qzt-pilot`）。它包含 `admin-bcrypt`（新选的管理员密码的 bcrypt 哈希，cost 12–16）、`mysql-password`、`mysql-root-password`、`redis-password` 和 `jwt-secret`。每个密钥独立生成，建议使用 64 个随机十六进制字符。凭据保持在 Secret 中，安装包和 values 均不包含密钥。数据库和文件使用独立 PVC。初次初始化移除样例账号、禁用演示模式与样例任务，审批模板默认停用。首次登录后在审批中心选择报销模板，配置真实审批人，再启用。数据库初始化只在空卷时执行，旧卷保留原账号、配置及单据。

从 `0.1.0` 升级时，可在现有 QZT 数据库执行 `repair-seed-utf8.sql` 修正两个初始中文值。脚本按字节匹配旧版写入的值，可以重复执行。

## Vasi 统一登录

在与 Vasi 相同的 Keycloak realm 创建专用的机密 OIDC 客户端。启用授权码流程并要求 S256 PKCE，回调 URL 填写 OA 的公开 HTTPS origin 加 `/prod-api/system/auth/vasi/callback`。将成员 realm 角色（默认 `qzt-user`）加入客户端作用域，并配置 realm 角色映射器，把角色写入 ID token 的 `realm_access.roles`。通过 Keycloak 给所需成员分配该角色。

在 OA 命名空间创建 Secret，把客户端密钥存到 `client-secret`。设置 Chart 的 `sso.enabled`、`sso.issuer`、`sso.clientId`、`sso.memberRole` 和 `sso.existingSecret`。IAM 的集群内入口若使用站点的私有 CA，还需将 CA 公共证书存入 OA 命名空间中 ConfigMap 的 `ca.crt`，并设置 `sso.caConfigMap`。智栖使用 `vasi-qzt-qzt` 客户端与 `qzt-vasi-oidc` Secret。

具有成员角色的用户首次登录时获得独立的 OA 普通员工账号，后续按 OIDC issuer 与 subject 识别同一个账号。已有 Vasi 浏览器会话可直接用于登录。Apeiron 内嵌的 OA 在新窗口完成认证，再返回内嵌工作台。已签发的 OA 会话最多有效一小时，重新登录时会检查成员角色。OA 管理员可以禁用对应的员工账号以撤销其 OA 会话。本地 OA 管理员仍可用密码登录。

## AI 接入

每个试点成员用自己的 QZT 账号生成 API Key，在 Apeiron 的「集成 → 自定义 MCP」选择 HTTP，填入 QZT 的 `/mcp` URL，并增加 `Authorization: Bearer <个人 API Key>`。工具集选择「OA 办公」和「审批中心」。本试点对外提供创建、提交报销单、待办查询、同意和驳回五个工具。当前报销审批流程的身份和审批人检查由 QZT 执行。

建议先用试点账号对 AI 说「建一张 128 元的交通费报销单，提交前让我看一下」。再用实际审批人账号查看待办并确认审批。只有该账号的密钥才能处理分配给它的任务。

## 本地验收和构建

从 QZT 根目录执行 `docker buildx build --load -t qzt-apeiron:local -f deploy/apeiron/Dockerfile .`，以独立测试命名空间安装 Chart，覆盖 `images.app.repository=qzt-apeiron` 和 `images.app.tag=local`。将 Service 的 8080 端口转发到本地 18089。在一次性环境中将测试管理员密码放入 `QZT_ADMIN_PASSWORD`，运行 `python3 deploy/apeiron/smoke.py`。脚本创建临时账号、配置报销审批流程并写入测试单据。

用于 Vasi 的应用包包含三个镜像（应用、MySQL、Redis）和 Helm Chart。集群部署应走 Vasi 的材料预览与部署预览。
