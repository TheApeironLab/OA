"""Check ordinary expense approvals and recorded payments in the local OA installation."""
import base64
import json
import os
from urllib.parse import urljoin, urlsplit
from urllib.request import urlopen


def run(h):
    owner = h.applicant["access_token"]
    reviewer = h.reviewer["access_token"]
    cashier = h.cashier["access_token"]
    h.configure("EXPENSE", [h.reviewer["user_id"]] * 4)
    preview = h.call("oa_workflow_preview", {"form_type": "EXPENSE"}, h.applicant_key)
    assert [step["name"] for step in preview] == ["部门负责人", "财务复核", "财务负责人", "总经理"]

    def form(amount):
        return {
            "title": "本地验收 · 通讯费", "expense_type": "COMMUNICATION",
            "amount": amount, "occur_date": "2026-01-08",
            "items": [{"item_type": "电话费", "amount": amount, "invoice_no": "TEST-INV"}],
        }

    def upload(row, data):
        return h.call("oa_document_upload", {
            "id": row, "form_type": "EXPENSE", "filename": "test-invoice.pdf", "kind": "INVOICE",
            "data_base64": base64.b64encode(data).decode(),
        }, h.applicant_key)

    def download(href):
        origin = os.environ.get("QZT_URL", "http://127.0.0.1:18089").rstrip("/")
        target = urljoin(origin, href)
        if urlsplit(target).netloc != urlsplit(origin).netloc:
            raise ValueError("Expected local test storage")
        with urlopen(target, timeout=10) as response:
            return response.read()

    for via_ai in (False, True):
        original = form("15.30")
        if via_ai:
            row = h.call("oa_expense_create", {**original, "items": json.dumps(original["items"])}, h.applicant_key)
        else:
            row = h.api("/oa/expenses", original, owner)
        row_id = row["id"]
        path = f"/oa/expenses/{row_id}"
        h.api(path, {**original, "receiving_account": {
            "account_name": "模拟员工", "bank_name": "虚构测试银行", "bank": "虚构测试支行", "account_no": "000000001234",
        }}, owner, "PUT")
        push = {"id": row_id, "form_type": "EXPENSE"}
        h.call("oa_workflow_submit", push, h.applicant_key, expect_error=True)
        h.api_error(path, None, reviewer, "GET")
        receipt_data = b"%PDF-1.4\n% Disposable version-one receipt\n%%EOF"
        att = upload(row_id, receipt_data)
        if not via_ai:
            h.configure("EXPENSE", [h.reviewer["user_id"], 0, h.reviewer["user_id"], h.manager["user_id"]])
            h.call("oa_workflow_submit", push, h.applicant_key, expect_error=True)
            blocked = h.api(path, token=owner)
            assert blocked["expense"]["approval_status"] == "NONE" and not blocked.get("approval_ids")
            h.configure("EXPENSE", [h.reviewer["user_id"]] * 4)
        if via_ai:
            instance = h.call("oa_expense_submit", {"expense_id": row_id}, h.applicant_key)["id"]
        else:
            instance = h.api("/approval/actions/push", {"form_type": "EXPENSE", "resource_id": row_id}, owner)["id"]
        h.call("oa_workflow_submit", push, h.applicant_key, expect_error=True)
        h.api_error(path, form("999.00"), owner, "PUT")
        h.api_error(f"/api/attachments/{att['id']}", None, owner, "DELETE")
        receipt = {"payment_date": "2026-01-09", "voucher_no": "TEST-RECEIPT"}
        h.api_error(path + "/mark-paid", receipt, cashier)
        snapshot_path = f"{path}/submissions/{instance}"
        snapshot = h.api(snapshot_path, token=reviewer)
        assert snapshot["expense"]["amount"] == "15.3" and snapshot["items"][0]["invoice_no"] == "TEST-INV"
        assert snapshot["evidence"][0]["id"] == att["id"]
        sign = f"{snapshot_path}/evidence/{att['id']}/sign"
        assert download(h.api(sign, token=reviewer)["url"]) == receipt_data
        if via_ai:
            h.reject(instance, h.reviewer, h.reviewer_key)
            h.api(f"/api/attachments/{att['id']}", token=owner, method="DELETE")
            revised = form("16.40")
            h.api(path, revised, owner, "PUT")
            new_att = upload(row_id, b"%PDF-1.4\n% Disposable revised receipt\n%%EOF")
            # The reviewer retains only the material in the original submission.
            assert download(h.api(sign, token=reviewer)["url"]) == receipt_data
            h.api_error(f"{snapshot_path}/evidence/{new_att['id']}/sign", None, reviewer, "GET")
            h.api_error(sign, None, cashier, "GET")
            assert h.api(snapshot_path, token=reviewer)["expense"]["amount"] == "15.3"
            instance = h.call("oa_workflow_submit", push, h.applicant_key)["id"]
            revised_snapshot = h.api(f"{path}/submissions/{instance}", token=reviewer)
            assert revised_snapshot["expense"]["amount"] == "16.4"
            assert [f["id"] for f in revised_snapshot["evidence"]] == [new_att["id"]]
        for _ in range(4):
            assert h.api(path, token=owner)["expense"]["approval_status"] == "APPROVING"
            h.approve(instance, h.reviewer, h.reviewer_key)
        assert h.api(path, token=owner)["expense"]["approval_status"] == "APPROVED"
        h.api_error(path + "/mark-paid", receipt, owner)
        h.api(path + "/mark-paid", receipt, cashier)
        h.api(path + "/mark-paid", receipt, cashier)
        h.api_error(path + "/mark-paid", {**receipt, "voucher_no": "REPLACEMENT"}, cashier)
        result = h.api(path, token=owner)
        assert result["expense"]["payment_status"] == 1 and result["payment"]["voucher_no"] == receipt["voucher_no"]
        assert result["payment"]["cashier_id"] == h.cashier["user_id"]
    print("报销两轮通过：网页和 AI 发起、四级审批、退回重提、历史文件下载、出纳权限和防重复登记")
