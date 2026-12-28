"""Run the ordinary public-seal scenario with disposable local accounts."""
import base64
import hashlib
import json
import secrets
import urllib.error
import urllib.parse
import urllib.request


def assert_denied(operation):
    try:
        operation()
    except urllib.error.HTTPError as exc:
        assert exc.code in (400, 403, 404), exc.code
        return
    except AssertionError:
        return
    raise AssertionError("seal operation unexpectedly allowed")


def transfer(h, path, token, content=None):
    headers = {"Authorization": f"Bearer {token}"}
    body = None
    if content is not None:
        boundary = secrets.token_hex(16)
        headers["Content-Type"] = f"multipart/form-data; boundary={boundary}"
        body = (
            f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="final.pdf"\r\n'
            'Content-Type: application/pdf\r\n\r\n'.encode()
            + content + f'\r\n--{boundary}--\r\n'.encode()
        )
    with urllib.request.urlopen(urllib.request.Request(
        h.origin + "/prod-api" + path, data=body, headers=headers,
    ), timeout=10) as response:
        if body is None:
            assert response.headers.get_content_type() == "application/octet-stream"
        return response.read()


def run(h):
    parsed = urllib.parse.urlsplit(h.origin)
    assert parsed.hostname in {"127.0.0.1", "localhost", "::1"}, "requires disposable loopback installation"
    h.configure("SEAL", [h.reviewer["user_id"], h.manager["user_id"]])
    owner = h.applicant["access_token"]
    reviewer = h.reviewer["access_token"]
    keeper = h.cashier["access_token"]
    seal = h.api("/oa/seals", {
        "name": "验收公章 " + secrets.token_hex(5), "type": "OFFICIAL",
        "status": 1, "keeper_id": h.cashier["user_id"],
    }, h.admin)
    assert_denied(lambda: h.api("/oa/seals", {"name": "越权", "type": "OFFICIAL"}, owner))
    assert any(s["id"] == seal["id"] for s in h.call("oa_seal_list", {}, h.applicant_key))
    fields = {"title": "项目说明用印", "reason": "本地验收",
              "copies": 2, "seal_date": "2026-12-07", "seal_id": seal["id"]}
    h.call("oa_seal_save", {**fields, "scope": "UNKNOWN"}, h.applicant_key, expect_error=True)

    # Round one starts via the web API, uploads by multipart and submits via MCP.
    # Round two starts via MCP and submits by the web API.
    for web_draft, scope in ((True, "GENERAL_NON_CONTRACT"), (False, "CONTRACT")):
        fields["scope"] = scope
        draft = h.api("/oa/seal-applications", fields, owner) if web_draft else h.call(
            "oa_seal_save", fields, h.applicant_key)
        resource_id = draft["id"]
        assert draft["applicant_id"] == h.applicant["user_id"]
        path = f"/oa/seal-applications/{resource_id}"
        push = {"form_type": "SEAL", "id": resource_id}
        h.call("oa_workflow_submit", push, h.applicant_key, expect_error=True)
        h.call("oa_seal_get", {"id": resource_id}, h.reviewer_key, expect_error=True)

        original = b"%PDF-1.4\nlocal OA acceptance document version one\n%%EOF"
        changed = b"%PDF-1.4\nlocal OA acceptance document version two\n%%EOF"
        upload = {
            **push, "filename": "final.pdf",
            "data_base64": base64.b64encode(original).decode(),
        }
        if web_draft:
            res = json.loads(transfer(h, path + "/documents", owner, original))
            assert res["code"] == 0, res.get("msg")
            doc = res["data"]
        else:
            doc = h.call("oa_document_upload", upload, h.applicant_key)
        assert doc["version"] == 1 and doc["sha256"] == hashlib.sha256(original).hexdigest()
        assert h.call("oa_document_upload", upload, h.applicant_key)["version"] == 1
        h.call("oa_workflow_submit", push, h.reviewer_key, expect_error=True)
        instance = h.call("oa_workflow_submit", push, h.applicant_key) if web_draft else h.api(
            "/approval/actions/push", {"form_type": "SEAL", "resource_id": resource_id}, owner)
        h.call("oa_document_upload", upload, h.applicant_key, expect_error=True)
        h.call("oa_workflow_submit", push, h.applicant_key, expect_error=True)
        assert transfer(h, path + "/documents/1", reviewer) == original
        assert_denied(lambda: transfer(h, path + "/documents/1", keeper))
        snap = h.api(f"{path}/submissions/{instance['id']}", token=reviewer)
        assert snap["sha256"] == doc["sha256"] and snap["copies"] == 2

        if web_draft:
            todos = h.call("approval_todo_list", {}, h.reviewer_key)["list"]
            task_id = next(t["id"] for t in todos if t["instance_id"] == instance["id"])
            h.call("approval_reject", {"task_id": task_id, "comment": "替换定稿后重提"}, h.reviewer_key)
            doc = h.call("oa_document_upload", {
                **upload, "data_base64": base64.b64encode(changed).decode(),
            }, h.applicant_key)
            assert doc["version"] == 2
            assert transfer(h, path + "/documents/1", reviewer) == original
            assert_denied(lambda: transfer(h, path + "/documents/2", reviewer))
            instance = h.call("oa_workflow_submit", push, h.applicant_key)

        completion = {"actual_copies": 2, "version": doc["version"], "sha256": doc["sha256"]}
        assert_denied(lambda: h.api(path + "/complete", completion, keeper))
        for person, key in ((h.reviewer, h.reviewer_key), (h.manager, h.manager_key)):
            assert h.api(path, token=owner)["approval_status"] == "APPROVING", "required seal review was skipped"
            h.approve(instance["id"], person, key)
        approved = h.api(path, token=owner)
        assert approved["approval_status"] == "APPROVED"
        assert approved["workflow"]["scope"] == scope
        assert not approved["workflow"]["completed_at"]
        queue = h.api("/oa/seal-applications?pending_keeper=true&page=1&page_size=100", token=keeper)
        assert any(a["id"] == resource_id for a in queue["list"])
        assert transfer(h, f"{path}/documents/{doc['version']}", keeper) == (changed if web_draft else original)
        assert_denied(lambda: h.api(path + "/complete", completion, owner))
        assert_denied(lambda: h.api(path + "/complete", {**completion, "actual_copies": 3}, keeper))
        assert_denied(lambda: h.api(path + "/complete", {**completion, "sha256": "0" * 64}, keeper))
        h.api(path + "/complete", completion, keeper)
        first = h.api(path, token=owner)["workflow"]
        h.api(path + "/complete", completion, keeper)
        final = h.call("oa_seal_get", {"id": resource_id}, h.applicant_key)["workflow"]
        assert final == first and final["completed_by"] == h.cashier["user_id"] and final["actual_copies"] == 2
        assert_denied(lambda: h.api(path + "/complete", {**completion, "actual_copies": 1}, keeper))
        queue = h.api("/oa/seal-applications?pending_keeper=true&page=1&page_size=100", token=keeper)
        assert all(a["id"] != resource_id for a in queue["list"])

    print("用章两轮通过：网页/MCP 交叉提交、退回换版、历史定稿、越权、待用印与重复办结")
