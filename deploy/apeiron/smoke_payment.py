"""Exercise payment requests with disposable identities supplied by the OA smoke harness."""
import base64


def run(h):
    applicant = h.applicant["access_token"]
    cashier = h.cashier["access_token"]
    reviewer = h.reviewer["access_token"]
    h.configure("PAYMENT", [h.reviewer["user_id"]] * 4 + [h.manager["user_id"]])
    h.configure("PAYMENT_RETRY", [h.reviewer["user_id"]])
    base = "/oa/payment-requests"
    form = {
        "category": "SERVICE", "ordinary_non_related": True,
        "beneficiary": "本地验收供应商", "bank": "验收银行", "account_no": "100000000001",
        "amount": "128.55", "purpose": "本地验收服务", "basis": "TEST-SERVICE-01",
    }
    receipt = {"date": "2026-01-10", "receipt_no": "TEST-RECEIPT-A"}
    evidence = base64.b64encode(b"%PDF-1.4\n% Disposable payment test evidence\n%%EOF").decode()

    def upload(row_id, key):
        return h.call("oa_document_upload", {
            "id": row_id, "form_type": "PAYMENT", "filename": "test.pdf",
            "data_base64": evidence,
        }, key)

    def approve_all(instance_id, row_id, steps, token):
        for index in range(steps):
            state = h.api(f"{base}/{row_id}", token=token)["approval_status"]
            assert state == "APPROVING", "a required approval stage was skipped"
            if steps == 5 and index == 4:
                h.approve(instance_id, h.manager, h.manager_key)
            else:
                h.approve(instance_id, h.reviewer, h.reviewer_key)
        assert h.api(f"{base}/{row_id}", token=token)["approval_status"] == "APPROVED"

    row_id = h.call("oa_payment_save", form, h.applicant_key)["id"]
    path = f"{base}/{row_id}"
    push = {"id": row_id, "form_type": "PAYMENT"}
    h.call("oa_workflow_submit", push, h.applicant_key, expect_error=True)
    att = upload(row_id, h.applicant_key)
    h.call("oa_payment_get", {"id": row_id}, h.reviewer_key, expect_error=True)
    h.call("oa_workflow_submit", push, h.reviewer_key, expect_error=True)
    h.call("oa_workflow_submit", {**push, "form_type": "PAYMENT_RETRY"}, h.applicant_key, expect_error=True)
    instance = h.call("oa_workflow_submit", push, h.applicant_key)["id"]
    h.api_error(path, {**form, "amount": "999.99"}, applicant, "PUT")
    h.api_error(path + "/mark-paid", receipt, cashier)
    snapshot = h.api(f"{path}/submissions/{instance}", token=reviewer)
    assert snapshot["terms"]["account_no"] == form["account_no"]
    assert snapshot["evidence"][0]["id"] == att["id"]
    assert h.api(f"{path}/submissions/{instance}/evidence/{att['id']}/sign", token=reviewer)["url"]
    approve_all(instance, row_id, 5, applicant)
    h.api_error(path + "/mark-paid", receipt, applicant)
    h.api(path + "/mark-paid", receipt, cashier)
    h.api(path + "/mark-paid", receipt, cashier)
    h.api_error(path + "/mark-paid", {**receipt, "receipt_no": "DIFFERENT"}, cashier)

    # A change must repeat the full approval chain on a separate, linked row.
    event = {"kind": "ACCOUNT_CHANGE", "date": "2026-01-11", "reason": "收款户名和账号有误"}
    change = h.api(path + "/return", event, cashier)["id"]
    assert h.api(path + "/return", event, cashier)["id"] == change
    h.api_error(path + "/mark-paid", receipt, cashier)
    change_path = f"{base}/{change}"
    h.api(change_path, {**form, "account_no": "200000000002"}, applicant, "PUT")
    upload(change, h.applicant_key)
    result = h.api("/approval/actions/push", {"form_type": "PAYMENT", "resource_id": change}, applicant)
    snapshot = h.api(f"{change_path}/submissions/{result['id']}", token=reviewer)
    assert snapshot["exception"]["previous_terms"]["account_no"] == form["account_no"]
    assert snapshot["terms"]["account_no"] == "200000000002"
    approve_all(result["id"], change, 5, applicant)

    # A bank entry error retains the approved account and goes to the finance director.
    event = {"kind": "BANK_RETRY", "date": "2026-01-12", "reason": "网银制单错误"}
    retry = h.api(change_path + "/return", event, cashier)["id"]
    retry_path = f"{base}/{retry}"
    h.api_error(retry_path, form, cashier, "PUT")
    upload(retry, h.cashier_key)
    result = h.call("oa_workflow_submit", {"id": retry, "form_type": "PAYMENT_RETRY"}, h.cashier_key)
    approve_all(result["id"], retry, 1, cashier)
    h.api(retry_path + "/mark-paid", {"date": "2026-01-13"}, cashier)
    final = h.api(retry_path, token=cashier)
    assert final["paid_date"] == "2026-01-13" and not final["receipt_no"]
    assert final["settlement_status"] == "PAID" and final["account_no"] == "200000000002"
    print("请款普通审批、改户重审、退回重办、账户快照、私有依据和出纳登记通过")
