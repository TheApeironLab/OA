#!/usr/bin/env python3
"""Exercise the QZT pilot in a disposable local installation."""
import json
import os
import secrets
import urllib.error
import urllib.parse
import urllib.request


origin = os.environ.get("QZT_URL", "http://127.0.0.1:18089").rstrip("/")
parsed = urllib.parse.urlsplit(origin)
if parsed.scheme != "http" or parsed.hostname not in {"127.0.0.1", "localhost"}:
    raise SystemExit("This smoke test only writes to a disposable loopback installation.")


def request(path, data=None, token=None, method=None):
    headers = {"Accept": "application/json, text/event-stream"}
    if data is not None:
        headers["Content-Type"] = "application/json"
    if token:
        headers["Authorization"] = f"Bearer {token}"
    req = urllib.request.Request(
        origin + path,
        json.dumps(data).encode() if data is not None else None,
        headers=headers,
        method=method,
    )
    with urllib.request.urlopen(req, timeout=8) as response:
        raw = response.read().decode()
        if response.headers.get_content_type() == "text/event-stream":
            return json.loads(next(line[6:] for line in raw.splitlines() if line.startswith("data: ")))
        return json.loads(raw)


def api(path, data=None, token=None, method=None):
    response = request("/prod-api" + path, data, token, method)
    assert response["code"] == 0, (path, response["code"], response.get("msg"))
    return response.get("data")


def rpc(method, params, key):
    return request("/mcp", {"jsonrpc": "2.0", "id": 1, "method": method, "params": params}, key)


def call(name, arguments, key, expect_error=False):
    response = rpc("tools/call", {"name": name, "arguments": arguments}, key)
    result = response.get("result", {})
    if expect_error:
        assert "error" in response or result.get("isError"), f"{name}: unexpectedly allowed"
        return
    assert "error" not in response and not result.get("isError"), (name, response)
    value = result["content"][0]["text"]
    try:
        return json.loads(value)
    except json.JSONDecodeError:
        return value


def login(username, password):
    return api("/system/auth/login", {"username": username, "password": password})


def test_user(admin, label, role_id, toolsets):
    username = "pilot_" + label + "_" + secrets.token_hex(3)
    password = secrets.token_urlsafe(24)
    api("/system/users", {"username": username, "password": password, "role_ids": [role_id]}, admin)
    identity = login(username, password)
    key = api("/system/api-keys", {"name": "Apeiron local smoke", "toolsets": toolsets}, identity["access_token"])
    return identity, key["api_key"]


def expense():
    return {
        "title": "交通费 · Apeiron 本地验收",
        "expense_type": "TRANSPORT",
        "occur_date": "2026-12-07",
        "amount": "128.00",
        "items": json.dumps([{"item_type": "TRANSPORT", "amount": "128.00", "occur_date": "2026-12-07"}]),
    }


def main():
    assert request("/healthz")["data"]["status"] == "ok"
    try:
        rpc("tools/list", {}, None)
    except urllib.error.HTTPError as error:
        assert error.code == 401
    else:
        raise AssertionError("MCP required no authentication")
    print("健康检查通过，匿名 MCP 被拒绝")

    admin = login("admin", os.environ["QZT_ADMIN_PASSWORD"])["access_token"]
    roles = api("/system/roles?page=1&page_size=100", token=admin)
    role_rows = roles if isinstance(roles, list) else roles["list"]
    employee_role = next(role["id"] for role in role_rows if role["code"] == "employee")
    applicant, applicant_key = test_user(admin, "applicant", employee_role, ["oa", "approval"])
    approver, approver_key = test_user(admin, "approver", employee_role, ["oa", "approval"])
    _, read_scope_key = test_user(admin, "scoped", employee_role, ["approval"])

    flow = api("/approval/flows/by-type?form_type=EXPENSE", token=admin)
    api(
        f"/approval/flows/{flow['id']}/design",
        {
            "nodes": [
                {"number": "start", "name": "提交", "node_type": "START", "execute_timing": "CREATE"},
                {"number": "manager", "name": "审批", "node_type": "APPROVER", "execute_timing": "CREATE"},
                {"number": "end", "name": "结束", "node_type": "END", "execute_timing": "CREATE"},
            ],
            "approvers": [{
                "node_number": "manager",
                "approver_type": "MEMBER",
                "approver_list": json.dumps([approver["user_id"]]),
                "multi_approver_mode": "ALL",
            }],
            "links": [
                {"from_node_number": "start", "to_node_number": "manager"},
                {"from_node_number": "manager", "to_node_number": "end"},
            ],
        },
        admin,
        "PUT",
    )
    api(f"/approval/flows/{flow['id']}/enable", {"enable": 1}, admin, "PUT")

    all_tools = rpc("tools/list", {}, applicant_key)["result"]["tools"]
    assert {tool["name"] for tool in all_tools} == {
        "oa_expense_create", "oa_expense_submit", "approval_todo_list", "approval_approve", "approval_reject",
    }
    call("oa_expense_create", expense(), read_scope_key, expect_error=True)
    call("oa_expense_create", {**expense(), "applicant_id": approver["user_id"]}, applicant_key, expect_error=True)
    print("MCP 仅列出五项试点工具，密钥范围与冒用申请人检查通过")

    draft = call("oa_expense_create", expense(), applicant_key)
    assert draft["applicant_id"] == applicant["user_id"]
    call("oa_expense_submit", {"expense_id": draft["id"]}, approver_key, expect_error=True)
    instance = call("oa_expense_submit", {"expense_id": draft["id"]}, applicant_key)
    call("oa_expense_submit", {"expense_id": draft["id"]}, applicant_key, expect_error=True)
    todos = call("approval_todo_list", {}, approver_key)["list"]
    row = next(todo for todo in todos if todo["instance_id"] == instance["id"])
    action = {"task_id": row["id"], "comment": "试点确认"}
    call("approval_approve", action, applicant_key, expect_error=True)
    call("approval_approve", action, approver_key)

    updated = api(f"/oa/expenses/{draft['id']}", token=applicant["access_token"])
    assert updated["expense"]["approval_status"] == "APPROVED", updated
    rejected = call("oa_expense_create", expense(), applicant_key)
    rejected_instance = call("oa_expense_submit", {"expense_id": rejected["id"]}, applicant_key)
    todos = call("approval_todo_list", {}, approver_key)["list"]
    row = next(todo for todo in todos if todo["instance_id"] == rejected_instance["id"])
    call("approval_reject", {"task_id": row["id"], "comment": "试点驳回"}, approver_key)
    updated = api(f"/oa/expenses/{rejected['id']}", token=applicant["access_token"])
    assert updated["expense"]["approval_status"] == "UNAPPROVED", updated
    print("报销建单、本人提交、审批人待办、越权拒绝、通过和驳回后回写均验证通过")


if __name__ == "__main__":
    main()
