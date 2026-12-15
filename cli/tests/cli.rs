use base64::{Engine, prelude::BASE64_STANDARD};
use serde_json::{Value, json};
use std::{
    io::Write,
    process::{Command, Output, Stdio},
    time::Duration,
};
use tiny_http::{Header, Response, Server};

const KEY: &str = "qzt_test_only";

fn oa(args: &[&str]) -> Command {
    let mut cmd = Command::new(env!("CARGO_BIN_EXE_oa"));
    cmd.env_remove("OA_TOKEN_FILE")
        .env_remove("OA_API_URL")
        .env_remove("OA_URL")
        .env_remove("OA_API_KEY")
        .args(args);
    cmd
}

fn output_json(out: Output) -> Value {
    assert!(
        out.status.success(),
        "{}",
        String::from_utf8_lossy(&out.stderr)
    );
    serde_json::from_slice(&out.stdout).unwrap()
}

fn dry(args: &[&str]) -> Value {
    output_json(oa(args).arg("--dry-run").output().unwrap())["params"].take()
}

fn draft(args: &[&str], input: Value) -> Output {
    let mut cmd = oa(args)
        .args(["-", "--dry-run"])
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap();
    cmd.stdin
        .take()
        .unwrap()
        .write_all(input.to_string().as_bytes())
        .unwrap();
    cmd.wait_with_output().unwrap()
}

fn serve(args: &[&str], code: u16, mime: &str, body: &str) -> (Output, Value) {
    let server = Server::http("127.0.0.1:0").unwrap();
    let child = oa(args)
        .env(
            "OA_URL",
            format!("http://{}/oa/expense", server.server_addr()),
        )
        .env("OA_API_KEY", KEY)
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap();
    let mut req = server
        .recv_timeout(Duration::from_secs(5))
        .unwrap()
        .unwrap();
    assert_eq!(req.url(), "/mcp");
    assert_eq!(req.method().as_str(), "POST");
    assert!(
        req.headers()
            .iter()
            .any(|h| h.field.equiv("Authorization") && h.value.as_str() == format!("Bearer {KEY}"))
    );
    let payload: Value = serde_json::from_reader(req.as_reader()).unwrap();
    let response = Response::from_string(body)
        .with_header(Header::from_bytes("Content-Type", mime).unwrap())
        .with_status_code(code);
    req.respond(response).unwrap();
    (child.wait_with_output().unwrap(), payload)
}

#[test]
fn expense_request_and_response() {
    let (out, req) = serve(
        &[
            "expense",
            "list",
            "--status",
            "approving",
            "--payment-status",
            "0",
            "--page",
            "2",
            "--compact",
        ],
        200,
        "application/json",
        r#"{"id":1,"jsonrpc":"2.0","result":{"content":[{"type":"text","text":"{\"list\":[],\"total\":0}"}]}}"#,
    );
    assert_eq!(
        req,
        json!({"id":1,"jsonrpc":"2.0","method":"tools/call","params":{"name":"oa_expense_list","arguments":{
            "page":2,"page_size":20,"approval_status":"APPROVING","payment_status":0
        }}})
    );
    assert_eq!(out.stdout, b"{\"list\":[],\"total\":0}\n");
    assert_eq!(output_json(out)["total"], 0);
}

#[test]
fn sse_ignores_notifications() {
    let (out, req) = serve(
        &["tools"],
        200,
        "text/event-stream; charset=utf-8",
        ": hello\r\ndata: {\"method\":\"progress\"}\r\n\r\nevent: message\r\ndata: {\"id\":1,\"jsonrpc\":\"2.0\",\r\ndata: \"result\":{\"tools\":[{\"name\":\"oa_expense_list\"}]}}\r\n\r\n",
    );
    assert_eq!(req["method"], "tools/list");
    assert_eq!(output_json(out), json!(["oa_expense_list"]));
}

#[test]
fn reports_http_rpc_and_tool_failures_without_key() {
    for (status, body, msg) in [
        (401, KEY, "401"),
        (403, KEY, "403"),
        (
            200,
            r#"{"id":1,"jsonrpc":"2.0","error":{"code":-32602,"message":"bad input"}}"#,
            "bad input",
        ),
        (
            200,
            r#"{"id":1,"jsonrpc":"2.0","result":{"isError":true,"content":[{"text":"denied qzt_test_only"}]}}"#,
            "denied",
        ),
        (200, r#"{"id":2,"jsonrpc":"2.0","result":{}}"#, "ID"),
        (200, "<html>", "OA_URL"),
    ] {
        let (out, _) = serve(&["expense", "get", "12"], status, "application/json", body);
        let error = String::from_utf8(out.stderr).unwrap();
        assert!(!out.status.success() && out.stdout.is_empty());
        assert!(error.contains(msg) && !error.contains(KEY), "{error}");
    }
}

#[test]
fn draft_keeps_decimal_strings_and_encodes_items() {
    let items = json!([{"item_type":"车票","amount":"10.20"}]);
    let input = json!({"title":"地铁","expense_type":"TRANSPORT","amount":"10.20","items":items});
    let req = output_json(draft(&["expense", "create"], input));
    assert_eq!(req["params"]["name"], "oa_expense_create");
    assert_eq!(req["params"]["arguments"]["items"], items.to_string());
    let update = output_json(draft(&["expense", "update", "7"], json!({"title":"修改"})));
    assert_eq!(
        update["params"]["arguments"],
        json!({"title":"修改","id":7})
    );
    for invalid in [
        json!({"id":9,"title":"覆盖"}),
        json!({"amount":1.1}),
        json!({"items":[]}),
    ] {
        assert!(!draft(&["expense", "update", "7"], invalid).status.success());
    }
}

#[test]
fn approval_requires_explicit_consent() {
    for args in [
        &["expense", "submit", "3"][..],
        &["approval", "approve", "2"],
        &["approval", "reject", "2", "--comment", "材料缺失"],
        &["payment-retry", "submit", "5"],
    ] {
        let out = oa(args).output().unwrap();
        assert!(!out.status.success());
        assert!(String::from_utf8_lossy(&out.stderr).contains("--yes"));
    }
    let (out, req) = serve(
        &["approval", "reject", "4", "--comment", "请补材料", "--yes"],
        200,
        "application/json",
        r#"{"id":1,"jsonrpc":"2.0","result":{"content":[{"text":"已驳回"}]}}"#,
    );
    assert_eq!(
        req["params"],
        json!({"name":"approval_reject","arguments":{"task_id":4,"comment":"请补材料"}})
    );
    assert_eq!(output_json(out), "已驳回");
}

#[test]
fn maps_workflow_ids_and_types() {
    assert_eq!(
        dry(&["payment-retry", "preview"])["arguments"],
        json!({"form_type":"PAYMENT_RETRY"})
    );
    assert_eq!(
        dry(&["seal", "snapshot", "3", "14"]),
        json!({"name":"oa_review_snapshot","arguments":{"form_type":"SEAL","id":3,"instance_id":14}})
    );
    assert_eq!(
        dry(&["expense", "submit", "9"])["arguments"],
        json!({"form_type":"EXPENSE","id":9})
    );
    assert_eq!(dry(&["payment", "get", "8"])["name"], "oa_payment_get");
    assert_eq!(dry(&["approval", "todo"])["name"], "approval_todo_list");
}

#[test]
fn attachment_uses_basename_and_hides_data_in_preview() {
    let args = [
        "expense",
        "upload",
        "7",
        "tests/cli.rs",
        "--kind",
        "invoice",
    ];
    let preview = dry(&args);
    assert_eq!(
        preview["arguments"],
        json!({"form_type":"EXPENSE","id":7,"filename":"cli.rs","kind":"INVOICE","data_base64":"[omitted]"})
    );
    let (out, req) = serve(
        &args,
        200,
        "application/json",
        r#"{"id":1,"jsonrpc":"2.0","result":{"content":[{"text":"ok"}]}}"#,
    );
    assert_eq!(output_json(out), "ok");
    assert_eq!(
        req["params"]["arguments"]["data_base64"],
        BASE64_STANDARD.encode(include_bytes!("cli.rs"))
    );
}

#[test]
fn rejects_invalid_ids_pagination_and_insecure_urls() {
    for args in [
        &["expense", "get", "0"][..],
        &["seal", "get", "9007199254740992"],
        &["approval", "todo", "--page-size", "101"],
        &["expense", "upload", "2", "Cargo.toml"],
    ] {
        assert!(!oa(args).arg("--dry-run").output().unwrap().status.success());
    }
    for url in [
        "http://example.com",
        "https://user:pwd@example.com",
        "https://example.com/?token=1",
    ] {
        let out = oa(&["tools"])
            .env("OA_URL", url)
            .env("OA_API_KEY", KEY)
            .output()
            .unwrap();
        assert!(!out.status.success() && String::from_utf8_lossy(&out.stderr).contains("OA_URL"));
    }
}

#[test]
fn payment_and_seal_saves_never_take_id_from_file() {
    let payment = json!({"category":"SERVICE","ordinary_non_related":true,"beneficiary":"示例","bank":"示例银行",
        "account_no":"0000000001","amount":"18.45","purpose":"测试","basis":"测试"});
    let create = output_json(draft(&["payment", "create"], payment.clone()));
    assert_eq!(create["params"]["name"], "oa_payment_save");
    assert_eq!(create["params"]["arguments"], payment);
    let mut seal = json!({"scope":"GENERAL_NON_CONTRACT","title":"测试","seal_id":4,"reason":"测试","seal_date":"2026-12-07","copies":2});
    let update = output_json(draft(&["seal", "update", "3"], seal.clone()));
    assert_eq!(update["params"]["name"], "oa_seal_save");
    seal["id"] = json!(3);
    assert_eq!(update["params"]["arguments"], seal);
    assert!(!draft(&["seal", "create"], seal).status.success());
}

#[test]
fn agent_credentials_never_fall_back() {
    for missing in ["OA_API_URL", "OA_TOKEN_FILE"] {
        let out = oa(&["tools"])
            .env("OA_API_KEY", KEY)
            .env("OA_API_URL", "https://oa.example.com/mcp")
            .env("OA_TOKEN_FILE", "/unused")
            .env_remove(missing)
            .output()
            .unwrap();
        assert!(!out.status.success());
        assert!(String::from_utf8_lossy(&out.stderr).contains(missing));
    }
}

#[cfg(unix)]
#[test]
fn browser_session_round_trip() {
    use base64::prelude::BASE64_URL_SAFE_NO_PAD;
    use sha2::{Digest, Sha256};
    use std::{fs, os::unix::fs::PermissionsExt, thread};
    let server = Server::http("127.0.0.1:0").unwrap();
    let dir = std::env::temp_dir().join(format!(
        "oa-login-{}-{}",
        std::process::id(),
        server.server_addr().to_ip().unwrap().port()
    ));
    fs::create_dir(&dir).unwrap();
    let opener = dir.join(if cfg!(target_os = "macos") {
        "open"
    } else {
        "xdg-open"
    });
    fs::write(
        &opener,
        "#!/bin/sh\necho \"$1\" > \"$XDG_CONFIG_HOME/link\"\n",
    )
    .unwrap();
    fs::set_permissions(&opener, fs::Permissions::from_mode(0o700)).unwrap();
    let spawn = |command| {
        oa(&[command])
            .env("OA_URL", format!("http://{}", server.server_addr()))
            .env("PATH", &dir)
            .env("XDG_CONFIG_HOME", &dir)
            .stdout(Stdio::piped())
            .stderr(Stdio::piped())
            .spawn()
            .unwrap()
    };
    let next = || {
        server
            .recv_timeout(Duration::from_secs(8))
            .unwrap()
            .expect("missing request")
    };
    let login = spawn("login");
    let config = next();
    assert_eq!(config.url(), "/prod-api/system/auth/vasi/config");
    config
        .respond(Response::from_string(r#"{"data":{"cli_enabled":true}}"#))
        .unwrap();
    let start = (0..200)
        .find_map(|_| {
            thread::sleep(Duration::from_millis(20));
            reqwest::Url::parse(fs::read_to_string(dir.join("link")).ok()?.trim()).ok()
        })
        .expect("missing browser request");
    assert_eq!(start.path(), "/prod-api/system/auth/vasi/cli/start");
    let param = |name: &str| {
        start
            .query_pairs()
            .find(|(key, _)| key == name)
            .unwrap()
            .1
            .into_owned()
    };
    let code = "a".repeat(43);
    let client = reqwest::blocking::Client::builder()
        .no_proxy()
        .build()
        .unwrap();
    for (state, status) in [("wrong".to_owned(), 400), (param("state"), 200)] {
        let cb = format!(
            "http://127.0.0.1:{}/callback?code={code}&state={state}",
            param("port")
        );
        assert_eq!(client.get(cb).send().unwrap().status(), status);
    }
    let mut exchange = next();
    assert_eq!(exchange.url(), "/prod-api/system/auth/vasi/cli/exchange");
    let body: Value = serde_json::from_reader(exchange.as_reader()).unwrap();
    assert_eq!(body["code"], code);
    assert_eq!(
        param("code_challenge"),
        BASE64_URL_SAFE_NO_PAD.encode(Sha256::digest(body["code_verifier"].as_str().unwrap()))
    );
    let token = format!("oa_cli_{}", "x".repeat(43));
    exchange
        .respond(Response::from_string(
            json!({"access_token":token,"expires_in":900}).to_string(),
        ))
        .unwrap();
    let out = login.wait_with_output().unwrap();
    assert!(!String::from_utf8_lossy(&out.stderr).contains(&token));
    let result = output_json(out);
    assert_eq!(result["logged_in"], true);
    assert!(!result.to_string().contains(&token));
    let file = fs::read_dir(dir.join("oa-cli"))
        .unwrap()
        .next()
        .unwrap()
        .unwrap()
        .path();
    assert_eq!(file.metadata().unwrap().permissions().mode() & 0o777, 0o600);
    let logout = spawn("logout");
    let request = next();
    assert_eq!(request.url(), "/prod-api/system/auth/vasi/cli/logout");
    assert!(
        request.headers().iter().any(
            |h| h.field.equiv("Authorization") && h.value.as_str() == format!("Bearer {token}")
        )
    );
    request.respond(Response::empty(204)).unwrap();
    assert_eq!(
        output_json(logout.wait_with_output().unwrap())["logged_in"],
        false
    );
    assert!(!file.exists());
    fs::remove_dir_all(dir).unwrap();
}
