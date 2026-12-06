# 行简 OA 接入 Apeiron

这是基于 QZT 提交 `ba83004acd389ad2181c3a5e57d68051e40bfdfc` 的 MIT 试点。构建镜像时保留根目录许可证。桌面网页和 MCP 使用同一地址，Apeiron 可用 Vasi 应用目录打开 QZT，并通过个人的自定义 MCP 连接器调用报销流程。

## 部署参数

用 Vasi 的应用包预览安装到独立的 `qzt/qzt` release，分类选 `application`，接入子域名填写 `qzt`。设置 `apeironOrigin` 为站点的 Apeiron HTTPS origin，并使用能维持数据的默认 StorageClass。应用 Ingress 使用 Vasi 分配的 TLS Secret。独立 Helm 安装也支持直接提供 `publicUrl` 及 `ingress.enabled/host/tlsSecret`。站点需验证浏览器和 Apeiron Agent 沙箱都能连接 QZT 的 HTTPS 入口。

在 QZT 命名空间私下提供 `existingSecret`（默认 `qzt-pilot`）。它包含 `admin-bcrypt`（新选的管理员密码的 bcrypt 哈希，cost 12–16）、`mysql-password`、`mysql-root-password`、`redis-password` 和 `jwt-secret`。每个密钥独立生成，建议使用 64 个随机十六进制字符。凭据保持在 Secret 中，安装包和 values 均不包含密钥。数据库和文件使用独立 PVC。初次初始化移除样例账号、禁用演示模式与样例任务，审批模板默认停用。首次登录后在审批中心选择报销模板，配置真实审批人，再启用。数据库初始化只在空卷时执行，旧卷保留原账号、配置及单据。

## AI 接入

每个试点成员用自己的 QZT 账号生成 API Key，在 Apeiron 的「集成 → 自定义 MCP」选择 HTTP，填入 QZT 的 `/mcp` URL，并增加 `Authorization: Bearer <个人 API Key>`。工具集选择「OA 办公」和「审批中心」。本试点对外提供创建、提交报销单、待办查询、同意和驳回五个工具。当前报销审批流程的身份和审批人检查由 QZT 执行。Apeiron Apps 使用普通网页入口，用户另行登录 QZT。

建议先用试点账号对 AI 说「建一张 128 元的交通费报销单，提交前让我看一下」。再用实际审批人账号查看待办并确认审批。只有该账号的密钥才能处理分配给它的任务。

## 本地验收和构建

从 QZT 根目录执行 `docker buildx build --load -t qzt-apeiron:local -f deploy/apeiron/Dockerfile .`，以独立测试命名空间安装 Chart，覆盖 `images.app.repository=qzt-apeiron` 和 `images.app.tag=local`。将 Service 的 8080 端口转发到本地 18089。在一次性环境中将测试管理员密码放入 `QZT_ADMIN_PASSWORD`，运行 `python3 deploy/apeiron/smoke.py`。脚本创建临时账号、配置报销审批流程并写入测试单据。

用于 Vasi 的应用包包含三个镜像（应用、MySQL、Redis）和 Helm Chart。集群部署应走 Vasi 的材料预览与部署预览。
