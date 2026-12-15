use anyhow::{Context, Result, bail, ensure};
use base64::{Engine, prelude::BASE64_URL_SAFE_NO_PAD};
use reqwest::{Url, blocking::Client};
use serde_json::{Value, json};
use sha2::{Digest, Sha256};
use std::{
    env,
    fs::{self, File, OpenOptions},
    io::{Read, Write},
    path::PathBuf,
    process::Command,
    time::{Duration, Instant},
};
use tiny_http::{Method, Response, Server};

use crate::mcp::{client, endpoint};

fn site() -> Result<Url> {
    endpoint(&env::var("OA_URL").context("请设置 OA_URL 为 OA 站点地址")?)
}

fn session_path(url: &Url) -> Result<PathBuf> {
    let base = env::var_os("XDG_CONFIG_HOME")
        .map(PathBuf::from)
        .or_else(|| env::var_os("HOME").map(|h| PathBuf::from(h).join(".config")))
        .context("无法确定个人配置目录")?;
    ensure!(base.is_absolute(), "个人配置目录必须是绝对路径");
    Ok(base
        .join("oa-cli")
        .join(format!("{:x}.session", Sha256::digest(url.as_str()))))
}

fn read_token(path: &std::path::Path) -> Result<String> {
    let file = File::open(path)?;
    ensure!(file.metadata()?.is_file(), "令牌路径必须是普通文件");
    let mut token = String::new();
    file.take(16385).read_to_string(&mut token)?;
    let token = token.trim();
    ensure!(
        !token.is_empty() && token.len() <= 16384 && token.bytes().all(|c| c.is_ascii_graphic()),
        "令牌格式错误"
    );
    Ok(token.to_owned())
}

fn agent_mode() -> bool {
    env::var_os("OA_TOKEN_FILE").is_some() || env::var_os("OA_API_URL").is_some()
}

pub fn credentials() -> Result<(Url, String)> {
    if agent_mode() {
        let url = endpoint(&env::var("OA_API_URL").context("缺少 Apeiron OA_API_URL")?)?;
        let path = env::var_os("OA_TOKEN_FILE").context("缺少 Apeiron OA_TOKEN_FILE")?;
        let token = read_token(&PathBuf::from(path)).context("请在 Apeiron 中重新进入 OA")?;
        ensure!(
            token.split('.').count() == 3
                && !token.starts_with("qzt_")
                && !token.starts_with("oa_cli_"),
            "需要 Apeiron 应用令牌"
        );
        return Ok((url, token));
    }
    let url = site()?;
    if let Some(key) = env::var_os("OA_API_KEY") {
        let key = key.to_str().context("OA_API_KEY 格式错误")?.trim();
        ensure!(
            key.starts_with("qzt_") && key.len() > 4 && key.bytes().all(|c| c.is_ascii_graphic()),
            "OA_API_KEY 应为 qzt_ 开头的个人 API Key"
        );
        return Ok((url, key.to_owned()));
    }
    let token = read_token(&session_path(&url)?).context("请先执行 oa login 或设置 OA_API_KEY")?;
    ensure!(token.starts_with("oa_cli_"), "请重新执行 oa login");
    Ok((url, token))
}

fn random() -> Result<String> {
    let mut bytes = [0u8; 32];
    getrandom::fill(&mut bytes).map_err(|_| anyhow::anyhow!("无法初始化登录随机数"))?;
    Ok(BASE64_URL_SAFE_NO_PAD.encode(bytes))
}

fn write_session(url: &Url, token: &str) -> Result<()> {
    let path = session_path(url)?;
    let dir = path.parent().unwrap();
    let mut dirs = fs::DirBuilder::new();
    let mut options = OpenOptions::new();
    #[cfg(unix)]
    {
        use std::os::unix::fs::{DirBuilderExt, OpenOptionsExt};
        dirs.mode(0o700);
        options.mode(0o600);
    }
    dirs.recursive(true).create(dir)?;
    let tmp = dir.join(random()?);
    let mut file = options.write(true).create_new(true).open(&tmp)?;
    let result = file
        .write_all(token.as_bytes())
        .and_then(|_| fs::rename(&tmp, &path));
    if result.is_err() {
        let _ = fs::remove_file(tmp);
    }
    Ok(result?)
}

fn browser(url: &Url) -> Result<()> {
    #[cfg(target_os = "macos")]
    let cmd = "open";
    #[cfg(target_os = "windows")]
    let cmd = "explorer";
    #[cfg(not(any(target_os = "macos", target_os = "windows")))]
    let cmd = "xdg-open";
    Command::new(cmd)
        .arg(url.as_str())
        .spawn()
        .context("无法启动默认浏览器")?;
    Ok(())
}

fn receive(server: &Server, state: &str) -> Result<String> {
    let deadline = Instant::now() + Duration::from_secs(300);
    let host = server.server_addr().to_string();
    loop {
        let request = server
            .recv_timeout(
                deadline
                    .checked_duration_since(Instant::now())
                    .context("登录已超时")?,
            )?
            .context("登录已超时")?;
        let url = Url::parse(&format!("http://{host}{}", request.url()))?;
        let param = |name: &str| {
            url.query_pairs()
                .find(|(k, _)| k == name)
                .map(|(_, v)| v.into_owned())
        };
        if request.method() != &Method::Get
            || !request
                .headers()
                .iter()
                .any(|h| h.field.equiv("Host") && h.value.as_str() == host)
            || url.path() != "/callback"
            || param("state").as_deref() != Some(state)
        {
            request.respond(Response::empty(400))?;
            continue;
        }
        let code = param("code");
        request.respond(
            Response::from_string("Return to the OA CLI to check sign-in.")
                .with_header(tiny_http::Header::from_bytes("Cache-Control", "no-store").unwrap())
                .with_header(
                    tiny_http::Header::from_bytes("Referrer-Policy", "no-referrer").unwrap(),
                ),
        )?;
        return code
            .filter(|c| c.len() == 43)
            .context("Vasi 登录未完成，请检查 OA 访问权限");
    }
}

fn sign_in(client: &Client, url: &Url) -> Result<Value> {
    let config: Value = client
        .get(url.join("/prod-api/system/auth/vasi/config")?)
        .send()?
        .error_for_status()?
        .json()?;
    ensure!(
        config["data"]["cli_enabled"] == true,
        "此站点尚未启用 OA CLI 浏览器登录，可使用个人 OA_API_KEY"
    );
    let server =
        Server::http("127.0.0.1:0").map_err(|_| anyhow::anyhow!("无法监听本机登录回调"))?;
    let port = server.server_addr().to_ip().unwrap().port();
    let verifier = random()?;
    let challenge = BASE64_URL_SAFE_NO_PAD.encode(Sha256::digest(verifier.as_bytes()));
    let state = random()?;
    let mut start = url.join("/prod-api/system/auth/vasi/cli/start")?;
    start
        .query_pairs_mut()
        .append_pair("port", &port.to_string())
        .append_pair("state", &state)
        .append_pair("code_challenge", &challenge);
    eprintln!("请在浏览器中核对 OA 账号并确认登录，5 分钟内有效。");
    browser(&start)?;
    let code = receive(&server, &state)?;
    let reply: Value = client
        .post(url.join("/prod-api/system/auth/vasi/cli/exchange")?)
        .json(&json!({"code":code,"code_verifier":verifier}))
        .send()?
        .error_for_status()?
        .json()?;
    let token = reply["access_token"].as_str().context("未返回 OA 会话")?;
    ensure!(
        token.starts_with("oa_cli_")
            && token.len() == 50
            && token.bytes().all(|c| c.is_ascii_graphic()),
        "OA 会话格式错误"
    );
    write_session(url, token)?;
    Ok(
        json!({"site":url.origin().ascii_serialization(),"logged_in":true,"expires_in":reply["expires_in"]}),
    )
}

pub fn session(login: bool, dry: bool) -> Result<Value> {
    ensure!(
        !agent_mode(),
        "Apeiron 自动管理 OA 身份，请在应用中重新连接"
    );
    ensure!(
        env::var_os("OA_API_KEY").is_none(),
        "当前显式设置了 OA_API_KEY，使用浏览器会话请先 unset OA_API_KEY"
    );
    let url = site()?;
    if dry {
        return Ok(
            json!({"site":url.origin().ascii_serialization(),"action":if login {"login"}else{"logout"}}),
        );
    }
    let client = client()?;
    if login {
        return sign_in(&client, &url);
    }
    let path = session_path(&url)?;
    if path.try_exists()? {
        let token = read_token(&path)?;
        fs::remove_file(&path)?;
        let result = client
            .post(url.join("/prod-api/system/auth/vasi/cli/logout")?)
            .bearer_auth(token)
            .send();
        if !result.is_ok_and(|r| r.status().is_success()) {
            bail!("已清除本机会话，服务端撤销未确认，会话将在到期后失效")
        }
    }
    Ok(json!({"logged_in":false}))
}
