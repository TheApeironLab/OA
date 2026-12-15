# OA 命令行

`oa` 是一个独立的 Rust 客户端，调用 OA 站点的 `/mcp` 接口。它沿用当前用户的工具集、角色权限和单据可见范围。以下命令面向已启用办公流程的 Apeiron OA 站点。

## 安装与连接

在仓库根目录使用稳定版 Rust 工具链安装。

```sh
cargo install --locked --path cli
oa --help
oa expense list --dry-run
```

### 在电脑上使用 Vasi 单点登录

将示例域名换成自己的 OA 站点，执行以下命令。在默认浏览器核对用户，确认本机登录。已有 Vasi 网页会话时可复用，无需安装 Vasi CLI。请只确认本人刚发起的请求。

```sh
export OA_URL=https://oa.example.com
oa login
oa tools
oa approval todo --page-size 5
oa logout
```

OA 站点需已发布 CLI 登录入口并启用 Vasi。登录时命令行在本机回环地址等待最多 5 分钟，使用一次性授权码和 PKCE 换取 15 分钟的 OA 会话。会话按站点保存在 `$XDG_CONFIG_HOME/oa-cli`（默认 `~/.config/oa-cli`，Unix 文件权限 0600）。过期后重新运行 `oa login`。`oa logout` 清除并撤销本站的当前 CLI 会话，浏览器登录不受影响。

### 在 Apeiron Agent 中使用

从应用目录打开 OA，直接执行 `oa tools`。平台注入 `OA_API_URL` 和 `OA_TOKEN_FILE`，命令每次调用都从文件读取当前的应用令牌。任一变量存在即启用此模式，缺少另一项或令牌失效时停止，重新进入 OA 后再试。请勿自行读取或复制文件，也无需运行 `oa login` 或配置自定义 MCP。CLI 直接访问 OA 的 `/mcp`。

### 兼容个人密钥

尚未升级的站点可在网页「个人中心 → API Key」创建个人密钥，按需勾选「OA 办公」和「审批中心」。在 zsh 或 Bash 中可隐藏输入密钥。显式设置的 `OA_API_KEY` 优先于本机浏览器会话，切回浏览器登录前执行 `unset OA_API_KEY`。

```sh
export OA_URL=https://oa.example.com
printf 'OA API Key > '
read -rs OA_API_KEY
printf '\n'
export OA_API_KEY
oa tools
oa expense list --status APPROVING --page-size 10
oa approval todo
```

- `OA_URL` 可使用站点根地址、`/oa/expense` 页面或 `/mcp` 地址。仅本机回环地址允许 HTTP，客户端不跟随重定向。
- `OA_API_KEY` 使用 `qzt_` 开头的个人密钥。客户端不保存密钥，用完可执行 `unset OA_API_KEY`。工具可见性由密钥决定，具体操作仍需角色授权。
- 成功时标准输出为 JSON，`--compact` 输出单行。失败时错误写入标准错误并返回非零退出码。写操作超时后应先查询状态，避免重复建单。
- `--dry-run` 仅在本地构造请求，不验证服务器权限和业务规则。预览隐藏附件内容，但会显示表单内容，注意保护账号和单据信息。
- `create`、`update` 和 `upload` 会立即保存。送审、通过和驳回必须显式加 `--yes`。请先核对单据、审批人和任务 ID。

## 在 Codex 中使用

安装命令行后，从仓库根目录将 [oa-cli 技能](skills/oa-cli/SKILL.md) 安装到用户技能目录。若已有同名技能，请先检查本地自定义配置。

```sh
mkdir -p ~/.agents/skills
test -e ~/.agents/skills/oa-cli || cp -R cli/skills/oa-cli ~/.agents/skills/
```

登录后，在可运行命令行的 Codex 会话中输入「$oa-cli 查一下我最近的 5 条审批待办」。也可以直接试「$oa-cli 演示一笔 8 元地铁报销，只预览，不保存」，无需密钥。若技能列表尚未刷新，重新打开 Codex 后再试。

## 从报销草稿到送审

将下面的示例保存为 `expense.json`。金额使用十进制字符串，明细合计须与总额一致。文件也可用 `-` 替代，从标准输入读取。

```json
{
  "title": "一月通讯费",
  "expense_type": "COMMUNICATION",
  "amount": "15.30",
  "occur_date": "2026-01-08",
  "items": [
    {"item_type": "话费", "amount": "15.30", "invoice_no": "EXAMPLE-001"}
  ]
}
```

```sh
oa expense create expense.json --dry-run
oa expense create expense.json
```

以下命令中的 `42` 换成创建结果的 `id`，附件使用实际文件。更新可只提供要改的字段，提供 `items` 时会整体替换明细。

```sh
oa expense get 42
echo '{"title":"一月通讯费补录"}' | oa expense update 42 -
oa expense upload 42 invoice.pdf --kind INVOICE
oa expense preview
oa expense submit 42 --comment '材料已附' --yes
oa approval initiated
```

| 费用类别 | 送审所需附件类型 |
| --- | --- |
| 通讯费 COMMUNICATION | INVOICE |
| 市内交通 TRANSPORT | VOUCHER 或 INVOICE |
| 办公用品 OFFICE | PURCHASE_APPROVAL、SALES_LIST、INVOICE |

每次上传一个非空文件，最大 10 MiB。草稿列表可用 `oa expense list --status NONE` 查询。审批中为 `APPROVING`，通过为 `APPROVED`，驳回通常为 `UNAPPROVED`。其他筛选项见 `oa expense list --help`。

## 审批和送审快照

```sh
oa approval todo --page 1 --page-size 20
oa expense snapshot 42 86
oa approval approve 91 --comment '核对无误' --dry-run
oa approval reject 91 --comment '请补充发票' --dry-run
oa approval processed
```

`snapshot` 的两个参数依次为单据 ID 和审批实例 ID。通过或驳回使用待办任务的 `id`，示例中为 `91`。确认后选择一种操作，将 `--dry-run` 改为 `--yes`。

## 请款与用章

`oa payment` 与 `oa seal` 也支持 `create`、`update`、`get`、`upload`、`preview`、`submit` 和 `snapshot`。更新须提供完整表单。文件中不带单据 ID，更新目标通过命令参数指定。付款登记和实际用印确认在网页办理。

```sh
oa payment create payment.json --dry-run
oa payment upload 12 voucher.pdf --dry-run
oa payment-retry preview
oa seal list
oa seal create seal.json --dry-run
oa seal upload 34 final.pdf --dry-run
```

请款示例 `payment.json` 中的 `ordinary_non_related` 表示经办人对普通非关联交易的确认，请按实际情况填写。退回重付使用 `oa payment-retry` 的 `preview`、`submit`、`snapshot`。

```json
{
  "category": "SERVICE", "ordinary_non_related": true,
  "beneficiary": "示例供应商", "bank": "示例银行", "account_no": "0000000001",
  "amount": "128.55", "purpose": "服务费", "basis": "EXAMPLE-002"
}
```

用章示例 `seal.json` 适用于普通非合同公章，`seal_id` 从 `oa seal list` 获取。附件为定稿 PDF。

```json
{
  "scope": "GENERAL_NON_CONTRACT", "title": "项目说明用印",
  "seal_id": 3, "reason": "对外说明", "seal_date": "2026-12-07", "copies": 2
}
```

## 本地验证

在仓库根目录运行。Rust 测试使用本机模拟端点。Go 联调测试在内存 SQLite 中创建临时员工和密钥，启动真实 MCP 服务并执行报销草稿的创建、修改、筛选和详情查询。

```sh
cargo fmt --manifest-path cli/Cargo.toml --check
cargo clippy --manifest-path cli/Cargo.toml --locked --all-targets -- -D warnings
cargo test --manifest-path cli/Cargo.toml --locked
cargo build --manifest-path cli/Cargo.toml --locked
(cd qzt-go-server && OA_CLI_BIN="$PWD/../cli/target/debug/oa" go test -count=1 ./internal/mcp -run '^Test(OACLI|Vasi)')
```

设置 `OA_TEST_REDIS=127.0.0.1:<端口>` 指向一次性 Redis 7 实例后，上面的 Go 测试还会覆盖模拟 Vasi 授权、嵌入登录、兑换重放和退出撤销。
