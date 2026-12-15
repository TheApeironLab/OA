use std::{env, io::Read, time::Duration};

use anyhow::{Context, Result, bail, ensure};
use reqwest::{Url, blocking::Client, header, redirect, retry};
use serde_json::{Value, json};

pub fn endpoint(site: &str) -> Result<Url> {
    let mut url = Url::parse(site).context("OA_URL 应为 OA 站点地址")?;
    let local = matches!(url.host_str(), Some("localhost" | "127.0.0.1" | "[::1]"));
    ensure!(
        url.scheme() == "https" || (local && url.scheme() == "http"),
        "OA_URL 必须使用 HTTPS，本机回环地址可使用 HTTP"
    );
    ensure!(
        url.username().is_empty()
            && url.password().is_none()
            && url.query().is_none()
            && url.fragment().is_none()
            && matches!(
                url.path().trim_end_matches('/'),
                "" | "/mcp" | "/oa/expense"
            ),
        "OA_URL 请使用不含凭据或查询参数的 OA 根地址、/mcp 或 /oa/expense"
    );
    url.set_path("/mcp");
    Ok(url)
}

pub fn client() -> Result<Client> {
    let mut builder = Client::builder()
        .redirect(redirect::Policy::none())
        .retry(retry::never())
        .connect_timeout(Duration::from_secs(10))
        .timeout(Duration::from_secs(60));
    if let Some(path) = env::var_os("SSL_CERT_FILE") {
        for cert in reqwest::Certificate::from_pem_bundle(
            &std::fs::read(path).context("无法读取 SSL_CERT_FILE")?,
        )? {
            builder = builder.add_root_certificate(cert);
        }
    }
    Ok(builder.build()?)
}

pub fn execute(request: &Value) -> Result<Value> {
    let (url, token) = crate::auth::credentials()?;
    let key = token.as_str();
    let client = client()?;
    let response = client
        .post(url)
        .header(header::ACCEPT, "application/json, text/event-stream")
        .bearer_auth(key)
        .json(request)
        .send()
        .context("OA 请求失败。如为写操作，请先核对单据状态再重试")?;
    let status = response.status();
    match status.as_u16() {
        401 if key.starts_with("qzt_") => bail!("HTTP 401，请检查 OA_API_KEY 是否有效或已过期"),
        401 if key.starts_with("oa_cli_") => bail!("HTTP 401，请重新执行 oa login"),
        401 => bail!("HTTP 401，应用令牌无效，请在 Apeiron 中重新进入 OA"),
        403 => bail!("HTTP 403，请检查账号状态和操作权限"),
        _ => ensure!(status.is_success(), "OA 返回 HTTP {status}"),
    }
    let sse = response
        .headers()
        .get(header::CONTENT_TYPE)
        .and_then(|h| h.to_str().ok())
        .is_some_and(|s| s.starts_with("text/event-stream"));
    let mut body = String::new();
    const LIMIT: u64 = 16 << 20;
    response
        .take(LIMIT + 1)
        .read_to_string(&mut body)
        .context("读取 OA 响应失败")?;
    ensure!(
        body.len() <= LIMIT as usize,
        "OA 响应超过 16 MiB，请减小分页大小"
    );
    let reply = decode(&body, sse).context("无效的 OA 响应，请检查 OA_URL")?;
    result(&reply, request["method"] == "tools/list")
        .map_err(|err| anyhow::anyhow!("{}", err.to_string().replace(key, "[redacted]")))
}

// The OA server uses stateless HTTP. Each POST returns one JSON-RPC reply,
// either directly or in an SSE event, possibly after progress notifications.
fn decode(body: &str, sse: bool) -> Result<Value> {
    if !sse {
        return Ok(serde_json::from_str(body)?);
    }
    let mut data = Vec::new();
    for line in body.lines().chain([""]) {
        if let Some(value) = line.strip_prefix("data:") {
            data.push(value);
        } else if line.is_empty() && !data.is_empty() {
            let event: Value = serde_json::from_str(&data.join("\n"))?;
            if event["id"] == 1 {
                return Ok(event);
            }
            data.clear();
        }
    }
    bail!("没有匹配的响应事件")
}

fn result(reply: &Value, list: bool) -> Result<Value> {
    ensure!(
        reply["jsonrpc"] == "2.0" && reply["id"] == 1,
        "OA 响应版本或 ID 不匹配"
    );
    if let Some(error) = reply.get("error") {
        bail!(
            "MCP 错误 {} · {}",
            error["code"],
            error["message"].as_str().unwrap_or("请求失败")
        );
    }
    let result = &reply["result"];
    if list {
        let tools = result["tools"].as_array().context("OA 未返回工具列表")?;
        let mut names = tools
            .iter()
            .filter_map(|t| t["name"].as_str())
            .collect::<Vec<_>>();
        names.sort_unstable();
        return Ok(json!(names));
    }
    let text = result["content"][0]["text"]
        .as_str()
        .context("OA 未返回工具结果")?;
    if result["isError"] == true {
        bail!("OA 操作失败 · {text}");
    }
    Ok(serde_json::from_str(text).unwrap_or_else(|_| text.into()))
}
