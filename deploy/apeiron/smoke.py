#!/usr/bin/env python3
"""Exercise the QZT pilot in a disposable local installation."""
import json
import os
import secrets
import sys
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
    api("/system/users", {"username": username, "password": password, "role_ids": role_id if isinstance(role_id, list) else [role_id]}, admin)
    identity = login(username, password)
    key = api("/system/api-keys", {"name": "Apeiron local smoke", "toolsets": toolsets}, identity["access_token"])
    return identity, key["api_key"]


def api_error(path, data, token, method=None):
    try:
        envelope = request("/prod-api" + path, data, token, method)
    except urllib.error.HTTPError as err:
        assert err.code in (400, 401, 403, 404, 409, 422), err.code
        return
    assert envelope["code"] != 0, path


def configure(form_type, reviewer_ids):
    flow = api("/approval/flows/by-type?form_type=" + form_type, token=admin)
    template = api("/approval/office/template?form_type=" + form_type, token=admin)
    for node, uid in zip(template["approvers"], reviewer_ids, strict=True):
        node.update(approver_type="MEMBER", approver_list=json.dumps([uid] if uid else []))
    api(f"/approval/flows/{flow['id']}/design", template, admin, "PUT")
    api(f"/approval/flows/{flow['id']}/enable", {"enable": 1}, admin, "PUT")


def decide(action, instance_id, identity, key):
    tasks = call("approval_todo_list", {"page_size": 100}, key)["list"]
    task = next(t for t in tasks if t["instance_id"] == instance_id)
    assert task["approver_id"] == identity["user_id"]
    call(action, {"task_id": task["id"], "comment": "本地验收"}, key)


def approve(instance_id, identity, key):
    decide("approval_approve", instance_id, identity, key)


def reject(instance_id, identity, key):
    decide("approval_reject", instance_id, identity, key)


def main():
    global admin, applicant, applicant_key, reviewer, reviewer_key, cashier, cashier_key, manager, manager_key
    import smoke_expense, smoke_payment, smoke_seal

    assert request("/healthz")["data"]["status"] == "ok"
    admin = login("admin", os.environ["QZT_ADMIN_PASSWORD"])["access_token"]
    rows = api("/system/roles?page=1&page_size=100", token=admin)
    roles = {r["code"]: r["id"] for r in (rows if isinstance(rows, list) else rows["list"])}
    scopes = ["oa", "approval"]
    applicant, applicant_key = test_user(admin, "applicant", roles["employee"], scopes)
    reviewer, reviewer_key = test_user(admin, "reviewer", roles["employee"], scopes)
    manager, manager_key = test_user(admin, "manager", roles["employee"], scopes)
    cashier, cashier_key = test_user(admin, "cashier", [roles["employee"], roles["oa_cashier"]], scopes)
    _, approval_only = test_user(admin, "scope", roles["employee"], ["approval"])
    call("oa_payment_save", {"purpose": "scope check"}, approval_only, expect_error=True)
    configure("EXPENSE", [reviewer["user_id"], 0, reviewer["user_id"], manager["user_id"]])
    call("oa_workflow_preview", {"form_type":"EXPENSE"}, applicant_key, expect_error=True)
    for suite in (smoke_expense, smoke_payment, smoke_seal):
        suite.run(sys.modules[__name__])
        print(suite.__name__ + " passed", flush=True)


if __name__ == "__main__":
    main()
