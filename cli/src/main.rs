mod auth;
mod commands;
mod mcp;

use anyhow::{Result, ensure};
use clap::Parser;
use commands::Command;

#[derive(Parser)]
#[command(
    name = "oa",
    version,
    about = "OA 办公命令行。设置 OA_URL 后执行 oa login，或使用 OA_API_KEY"
)]
struct Cli {
    #[command(subcommand)]
    command: Command,
    /// 仅检查并打印请求，不使用密钥或访问网络。附件内容省略
    #[arg(long, global = true)]
    dry_run: bool,
    /// 确认送审、通过或驳回
    #[arg(long, global = true)]
    yes: bool,
    /// 输出单行 JSON
    #[arg(long, global = true)]
    compact: bool,
}

fn main() -> Result<()> {
    let cli = Cli::parse();
    if matches!(cli.command, Command::Login | Command::Logout) {
        println!(
            "{}",
            auth::session(matches!(cli.command, Command::Login), cli.dry_run)?
        );
        return Ok(());
    }
    let mut request = cli.command.request()?;
    let result = if cli.dry_run {
        if let Some(data) = request.pointer_mut("/params/arguments/data_base64") {
            *data = "[omitted]".into();
        }
        request
    } else {
        if let Some(name) = request["params"]["name"].as_str() {
            ensure!(
                cli.yes
                    || !matches!(
                        name,
                        "oa_workflow_submit" | "approval_approve" | "approval_reject"
                    ),
                "此操作需要 --yes 确认，可先使用 --dry-run 检查请求"
            );
        }
        mcp::execute(&request)?
    };
    if cli.compact {
        println!("{result}");
    } else {
        println!("{result:#}");
    }
    Ok(())
}
