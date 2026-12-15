use std::{
    fs::File,
    io::{self, Read},
    path::{Path, PathBuf},
};

use anyhow::{Context, Result, ensure};
use base64::{Engine, prelude::BASE64_STANDARD};
use clap::{Args, Subcommand, value_parser};
use serde_json::{Value, json};

// The Go MCP handlers read numbers as float64.
fn id_parser() -> clap::builder::RangedU64ValueParser {
    value_parser!(u64).range(1..=9_007_199_254_740_991)
}

#[derive(Subcommand)]
pub enum Command {
    /// 用默认浏览器通过 Vasi 登录，建立本站 OA CLI 会话
    Login,
    /// 撤销并清除本站 OA CLI 会话
    Logout,
    /// 检查连接并列出当前密钥可见的工具
    Tools,
    /// 报销单
    #[command(subcommand)]
    Expense(Expense),
    /// 请款单
    #[command(subcommand)]
    Payment(Document),
    /// 退回重付审批
    #[command(subcommand)]
    PaymentRetry(Workflow),
    /// 用章申请
    #[command(subcommand)]
    Seal(Seal),
    /// 我的审批
    #[command(subcommand)]
    Approval(Approval),
}

#[derive(Args)]
pub struct Page {
    #[arg(long, default_value_t = 1, value_parser = value_parser!(u32).range(1..))]
    page: u32,
    #[arg(long, default_value_t = 20, value_parser = value_parser!(u8).range(1..=100))]
    page_size: u8,
}

impl Page {
    fn args(&self) -> Value {
        json!({"page": self.page, "page_size": self.page_size})
    }
}

#[derive(Subcommand)]
pub enum Expense {
    /// 按审批状态、费用类别、打款状态和申请人筛选报销单
    List {
        #[command(flatten)]
        page: Page,
        #[arg(long, value_parser = ["NONE", "APPROVING", "APPROVED", "UNAPPROVED", "REJECTED", "REVOKED"], ignore_case = true)]
        status: Option<String>,
        #[arg(long, value_parser = ["OFFICE", "COMMUNICATION", "TRANSPORT", "TRAVEL", "HOSPITALITY", "OTHER"], ignore_case = true)]
        expense_type: Option<String>,
        /// 0 未打款，1 已打款
        #[arg(long, value_parser = value_parser!(u8).range(0..=1))]
        payment_status: Option<u8>,
        #[arg(long, value_parser = id_parser())]
        applicant_id: Option<u64>,
    },
    #[command(flatten)]
    Document(Document),
}

#[derive(Subcommand)]
pub enum Seal {
    /// 列出可选公章
    List {
        #[arg(long, default_value_t = 1, value_parser = value_parser!(u32).range(1..))]
        page: u32,
    },
    #[command(flatten)]
    Document(Document),
}

#[derive(Subcommand)]
pub enum Document {
    /// 查看单据详情
    Get {
        #[arg(value_parser = id_parser())]
        id: u64,
    },
    /// 新建草稿，传入 JSON 文件或 - 读取标准输入
    Create { file: PathBuf },
    /// 更新草稿。报销支持部分字段，请款和用章须提供完整表单
    Update {
        #[arg(value_parser = id_parser())]
        id: u64,
        file: PathBuf,
    },
    /// 上传私有材料，报销必须指定 --kind
    Upload {
        #[arg(value_parser = id_parser())]
        id: u64,
        file: PathBuf,
        #[arg(long, value_parser = ["INVOICE", "PURCHASE_APPROVAL", "SALES_LIST", "VOUCHER"], ignore_case = true)]
        kind: Option<String>,
    },
    #[command(flatten)]
    Workflow(Workflow),
}

#[derive(Subcommand)]
pub enum Workflow {
    /// 预览当前用户的审批路径
    Preview,
    /// 按单据 ID 和审批实例 ID 查看送审时的快照
    Snapshot {
        #[arg(value_parser = id_parser())]
        id: u64,
        #[arg(value_parser = id_parser())]
        instance_id: u64,
    },
    /// 提交单据审批，需 --yes
    Submit {
        #[arg(value_parser = id_parser())]
        id: u64,
        #[arg(long)]
        comment: Option<String>,
    },
}

#[derive(Subcommand)]
pub enum Approval {
    /// 我的待办
    Todo(Page),
    /// 我的已办
    Processed(Page),
    /// 我发起的审批
    Initiated(Page),
    /// 通过待办任务，需 --yes
    Approve {
        #[arg(value_parser = id_parser())]
        task_id: u64,
        #[arg(long)]
        comment: Option<String>,
    },
    /// 驳回待办任务，需 --yes
    Reject {
        #[arg(value_parser = id_parser())]
        task_id: u64,
        #[arg(long)]
        comment: String,
    },
}

fn call(name: &str, mut args: Value) -> Value {
    if let Some(obj) = args.as_object_mut() {
        obj.retain(|_, v| !v.is_null());
    }
    json!({"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":name,"arguments":args}})
}

impl Command {
    pub fn request(self) -> Result<Value> {
        Ok(match self {
            Self::Login | Self::Logout => unreachable!(),
            Self::Tools => json!({"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}),
            Self::Expense(Expense::List {
                page,
                status,
                expense_type,
                payment_status,
                applicant_id,
            }) => {
                let mut args = page.args();
                args["approval_status"] = json!(status.map(|s| s.to_ascii_uppercase()));
                args["expense_type"] = json!(expense_type.map(|s| s.to_ascii_uppercase()));
                args["payment_status"] = json!(payment_status);
                args["applicant_id"] = json!(applicant_id);
                call("oa_expense_list", args)
            }
            Self::Expense(Expense::Document(doc)) => doc.request("EXPENSE")?,
            Self::Payment(doc) => doc.request("PAYMENT")?,
            Self::PaymentRetry(flow) => flow.request("PAYMENT_RETRY"),
            Self::Seal(Seal::List { page }) => call("oa_seal_list", json!({"page":page})),
            Self::Seal(Seal::Document(doc)) => doc.request("SEAL")?,
            Self::Approval(action) => match action {
                Approval::Todo(p) => call("approval_todo_list", p.args()),
                Approval::Processed(p) => call("approval_processed_list", p.args()),
                Approval::Initiated(p) => call("approval_initiated_list", p.args()),
                Approval::Approve { task_id, comment } => call(
                    "approval_approve",
                    json!({ "task_id": task_id, "comment":comment }),
                ),
                Approval::Reject { task_id, comment } => {
                    ensure!(!comment.trim().is_empty(), "请填写驳回原因");
                    call(
                        "approval_reject",
                        json!({ "task_id": task_id, "comment":comment }),
                    )
                }
            },
        })
    }
}

impl Workflow {
    fn request(self, form: &str) -> Value {
        match self {
            Self::Preview => call("oa_workflow_preview", json!({"form_type":form})),
            Self::Snapshot { id, instance_id } => call(
                "oa_review_snapshot",
                json!({"form_type":form,"id":id,"instance_id":instance_id}),
            ),
            Self::Submit { id, comment } => call(
                "oa_workflow_submit",
                json!({"form_type":form,"id":id,"comment":comment}),
            ),
        }
    }
}

impl Document {
    fn request(self, form: &str) -> Result<Value> {
        let prefix = format!("oa_{}", form.to_ascii_lowercase());
        match self {
            Self::Get { id } => Ok(call(&format!("{prefix}_get"), json!({"id":id}))),
            Self::Create { file } => draft(form, &file, None),
            Self::Update { id, file } => draft(form, &file, Some(id)),
            Self::Upload { id, file, kind } => {
                ensure!(
                    (form == "EXPENSE") == kind.is_some(),
                    "仅报销附件需要且必须指定 --kind"
                );
                let name = file
                    .file_name()
                    .and_then(|s| s.to_str())
                    .context("无效的附件文件名")?;
                const MAX: u64 = 10 << 20;
                let mut data = Vec::new();
                File::open(&file)
                    .context("无法打开附件")?
                    .take(MAX + 1)
                    .read_to_end(&mut data)?;
                ensure!(
                    !data.is_empty() && data.len() <= MAX as usize,
                    "附件不能为空或超过 10 MiB"
                );
                Ok(call(
                    "oa_document_upload",
                    json!({"form_type":form,"id":id,"filename":name,
                    "kind":kind.map(|s| s.to_ascii_uppercase()),"data_base64":BASE64_STANDARD.encode(data)}),
                ))
            }
            Self::Workflow(action) => Ok(action.request(form)),
        }
    }
}

fn draft(form: &str, path: &Path, id: Option<u64>) -> Result<Value> {
    let input: Box<dyn Read> = if path == Path::new("-") {
        Box::new(io::stdin().lock())
    } else {
        Box::new(io::BufReader::new(
            File::open(path).context("无法打开草稿文件")?,
        ))
    };
    let mut args: Value = serde_json::from_reader(input).context("草稿 JSON 格式错误")?;
    let fields = args.as_object_mut().context("请提供一个 JSON 对象")?;
    ensure!(
        !fields.is_empty() && !fields.contains_key("id"),
        "草稿不能为空，更新请使用 update 并单独指定 ID"
    );
    let tool = match form {
        "EXPENSE" => {
            for (k, v) in fields.iter() {
                ensure!(
                    match k.as_str() {
                        "title" | "expense_type" | "amount" | "occur_date" | "description" =>
                            v.is_string(),
                        "items" => v.as_array().is_some_and(|rows| !rows.is_empty()
                            && rows.iter().all(|row| row["amount"].is_string())),
                        _ => false,
                    },
                    "报销字段 {k} 无效，金额须为字符串，items 须为非空明细数组"
                );
            }
            if let Some(rows) = fields.get_mut("items") {
                // oa_expense_{create,update} expect the line items as JSON text.
                *rows = Value::String(rows.to_string());
            }
            if id.is_some() {
                "oa_expense_update"
            } else {
                for field in ["title", "expense_type", "amount", "items"] {
                    ensure!(fields.contains_key(field), "缺少报销字段 {field}");
                }
                "oa_expense_create"
            }
        }
        "PAYMENT" => {
            for field in [
                "category",
                "beneficiary",
                "bank",
                "account_no",
                "amount",
                "purpose",
                "basis",
            ] {
                ensure!(args[field].is_string(), "请款字段 {field} 须为字符串");
            }
            ensure!(
                args["ordinary_non_related"].is_boolean(),
                "请明确指定 ordinary_non_related 布尔值"
            );
            "oa_payment_save"
        }
        "SEAL" => {
            for field in ["scope", "title", "reason", "seal_date"] {
                ensure!(args[field].is_string(), "用章字段 {field} 须为字符串");
            }
            for field in ["seal_id", "copies"] {
                ensure!(
                    args[field]
                        .as_u64()
                        .is_some_and(|n| (1..=9_007_199_254_740_991).contains(&n)),
                    "用章字段 {field} 须为正整数"
                );
            }
            "oa_seal_save"
        }
        _ => unreachable!(),
    };
    if let Some(id) = id {
        args["id"] = json!(id);
    }
    Ok(call(tool, args))
}
