package service

import (
	"context"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"qzt-go-server/internal/app"
	oamodel "qzt-go-server/internal/model/oa"
	"qzt-go-server/internal/repository"
)

func TestSealReviewAndFulfillment(t *testing.T) {
	for _, scope := range []string{oamodel.GeneralSealScope, oamodel.ContractSealScope} {
		t.Run(scope, func(t *testing.T) {
			testSealReviewAndFulfillment(t, scope)
		})
	}
}

func testSealReviewAndFulfillment(t *testing.T, scope string) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	old := app.DB
	app.DB = db
	t.Cleanup(func() { app.DB = old; conn.Close() })
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	denied := func(err error) {
		t.Helper()
		if err == nil {
			t.Fatal("expected operation to be refused")
		}
	}
	must(db.AutoMigrate(&oamodel.SealWorkflow{}, &oamodel.OaSeal{}, &oamodel.OaSealApplication{}, &oamodel.SealDocument{}, &oamodel.SealSubmission{}))
	must(db.Exec("CREATE TABLE approval_instance(id INTEGER PRIMARY KEY, type TEXT,resource_id INTEGER,approval_status TEXT,deleted_at DATETIME NULL)").Error)
	must(db.Exec("CREATE TABLE approval_task(instance_id INTEGER,approver_id INTEGER,deleted_at DATETIME NULL)").Error)
	must(db.Exec("CREATE TABLE sys_user(id INTEGER PRIMARY KEY, status INT, deleted_at DATETIME NULL)").Error)
	must(db.Exec("INSERT INTO sys_user(id,status) VALUES(20,1)").Error)
	must(db.Exec("CREATE TABLE sys_role(id INTEGER PRIMARY KEY, code TEXT, status INT, deleted_at DATETIME NULL)").Error)
	must(db.Exec("CREATE TABLE sys_user_role(sys_user_id INT, sys_role_id INT)").Error)
	must(db.Exec("INSERT INTO sys_role(id,code,status) VALUES(1,'oa_seal_admin',1)").Error)
	must(db.Exec("INSERT INTO sys_user_role VALUES(30,1)").Error)
	keeper := uint(20)
	const owner = uint(10)
	seal := oamodel.OaSeal{Name: "试点公章", Type: "OFFICIAL", Status: 1, KeeperID: &keeper}
	must(db.Create(&seal).Error)
	date, err := parseDateTimeField("2026-01-02")
	must(err)
	a := oamodel.OaSealApplication{SealDate: date, Title: "项目说明", SealID: seal.ID, ApprovalStatus: "NONE", ApplicantID: owner, ApplicationNo: "seal-test", Copies: 2, Reason: "对外说明", Workflow: &oamodel.SealWorkflow{Scope: oamodel.GeneralSealScope}}
	must(db.Create(&a).Error)
	ctx := context.Background()
	svc := NewSealApplicationService()
	denied(validateSealApplication(ctx, "UNKNOWN", seal.ID))
	contractSeal := oamodel.OaSeal{Name: "合同章", Type: "CONTRACT", Status: 1, KeeperID: &keeper}
	must(db.Create(&contractSeal).Error)
	denied(validateSealApplication(ctx, scope, contractSeal.ID))
	id := a.ID
	must(svc.Update(ctx, id, &UpdateSealApplicationRequest{
		Scope: scope, Title: a.Title, SealID: seal.ID, Copies: a.Copies, Reason: a.Reason,
	}, owner))
	denied(ValidateSealSubmission(ctx, id, owner)) // draft requires actual bytes
	_, err = svc.UploadDocument(ctx, id, 99, "a.txt", []byte("v1"))
	denied(err)
	doc, err := svc.UploadDocument(ctx, id, owner, "a.txt", []byte("v1"))
	must(err)
	retry, err := svc.UploadDocument(ctx, id, owner, "a.txt", []byte("v1"))
	must(err)
	if retry.Version != 1 || retry.SHA256 != doc.SHA256 {
		t.Fatal("upload retry changed the version")
	}
	_, err = svc.DownloadDocument(ctx, id, 1, 99)
	denied(err)
	submit := func(instanceID uint) {
		must(repository.Transaction(ctx, func(ctx context.Context) error {
			if err := ValidateSealSubmission(ctx, id, owner); err != nil {
				return err
			}
			tx := repository.DBFrom(ctx)
			if err := tx.Exec("INSERT INTO approval_instance(id,type,resource_id,approval_status) VALUES(?, 'SEAL',?,'APPROVING')", instanceID, id).Error; err != nil {
				return err
			}
			if err := BindSealApproval(ctx, id, instanceID); err != nil {
				return err
			}
			return tx.Model(&a).Update("approval_status", "APPROVING").Error
		}))
	}
	submit(1)
	must(db.Exec("INSERT INTO approval_task(instance_id,approver_id) VALUES(1,41)").Error)
	_, err = svc.DownloadDocument(ctx, id, 1, 41)
	must(err)
	_, err = svc.UploadDocument(ctx, id, owner, "a.txt", []byte("v2"))
	denied(err)
	registry := NewSealService()
	denied(registry.Delete(ctx, seal.ID, 30))
	denied(registry.Update(ctx, seal.ID, &UpdateSealRequest{}, 99))
	must(db.Model(&a).Update("approval_status", "UNAPPROVED").Error)
	must(db.Exec("UPDATE approval_instance SET approval_status='UNAPPROVED' WHERE id=1").Error)
	newDoc, err := svc.UploadDocument(ctx, id, owner, "a.txt", []byte("v2"))
	must(err)
	if newDoc.Version != 2 || newDoc.SHA256 == doc.SHA256 {
		t.Fatal("replacement lost its identity")
	}
	_, err = svc.DownloadDocument(ctx, id, 2, 41)
	denied(err)
	submit(2)
	prior, err := svc.Submission(ctx, id, 1, 41)
	must(err)
	if prior.ApplicationNo != a.ApplicationNo || prior.Version != 1 || prior.SHA256 != doc.SHA256 || prior.Reason != a.Reason {
		t.Fatal("review history lost the original submission")
	}
	_, err = svc.Submission(ctx, id, 2, 41)
	denied(err)
	_, err = svc.DownloadDocument(ctx, id, 1, 41)
	must(err)
	must(db.Exec("INSERT INTO approval_task(instance_id,approver_id) VALUES(2,42)").Error)
	req := &CompleteSealRequest{ActualCopies: 2, Version: 2, SHA256: newDoc.SHA256}
	denied(svc.Complete(ctx, id, keeper, req))
	must(db.Model(&a).Update("approval_status", "APPROVED").Error)
	denied(svc.Complete(ctx, id, keeper, req)) // linked approved instance required
	must(db.Exec("UPDATE approval_instance SET approval_status='APPROVED' WHERE id=2").Error)
	denied(svc.Complete(ctx, id, owner, req))
	denied(svc.Complete(ctx, id, keeper, &CompleteSealRequest{ActualCopies: 2, Version: 1, SHA256: doc.SHA256}))
	must(svc.Complete(ctx, id, keeper, req))
	w, err := svc.GetByID(ctx, id, keeper)
	must(err)
	if w.Workflow.Scope != scope || w.Workflow.CompletedAt == nil || w.Workflow.CompletedBy != keeper || w.Workflow.ActualCopies != 2 {
		t.Fatal("missing completion audit")
	}
	must(svc.Complete(ctx, id, keeper, req))
	after, err := svc.GetByID(ctx, id, keeper)
	must(err)
	if !w.Workflow.CompletedAt.Equal(*after.Workflow.CompletedAt) {
		t.Fatal("retry altered timestamp")
	}
	denied(svc.Complete(ctx, id, keeper, &CompleteSealRequest{ActualCopies: 1, Version: 2, SHA256: newDoc.SHA256}))
	list, total, err := svc.List(ctx, 1, 10, "", "", "", 0, 99)
	must(err)
	if total != 0 || len(list) != 0 {
		t.Fatal("unrelated employee saw a seal request")
	}
	locked, err := svc.DownloadDocument(ctx, id, 2, keeper)
	must(err)
	if string(locked.Content) != "v2" {
		t.Fatal("wrong final bytes")
	}
}
