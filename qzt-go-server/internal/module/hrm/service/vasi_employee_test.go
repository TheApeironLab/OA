package service

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"qzt-go-server/internal/app"
	"qzt-go-server/internal/model"
	hrm "qzt-go-server/internal/model/hrm"
	"qzt-go-server/internal/repository"
)

func TestVasiEmployeeLifecycleAndScope(t *testing.T) {
	t.Setenv("VASI_DIRECTORY_ENABLED", "false")
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	prev := app.DB
	app.DB = db
	t.Cleanup(func() { app.DB = prev; sqlDB.Close() })
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.AutoMigrate(&model.SysMenu{}, &model.SysRole{}, &model.SysUser{}, &hrm.HrmDepartment{}, &hrm.HrmPosition{}, &hrm.HrmEmployee{}, &hrm.HrmPositionChange{}))
	must(db.Exec("CREATE TABLE oa_vasi_directory_member(user_id integer primary key,scope_hash text,username text,display_name text)").Error)
	dept := hrm.HrmDepartment{Name: "技术", Code: "TECH", Status: 1}
	dept2 := hrm.HrmDepartment{Name: "财务", Code: "FIN", Status: 1}
	must(db.Create(&dept).Error)
	must(db.Create(&dept2).Error)
	pos := hrm.HrmPosition{Name: "工程师", Code: "ENG", DepartmentID: dept.ID, Status: 1}
	pos2 := hrm.HrmPosition{Name: "会计", Code: "ACC", DepartmentID: dept2.ID, Status: 1}
	must(db.Create(&pos).Error)
	must(db.Create(&pos2).Error)
	super := model.SysRole{Code: "super_admin", Name: "超级管理员"}
	must(db.Create(&super).Error)
	menu := model.SysMenu{Name: "编辑员工", Permission: "hrm:employee:edit", Status: 1}
	add := model.SysMenu{Name: "添加员工", Permission: "hrm:employee:add", Status: 1}
	must(db.Create(&menu).Error)
	must(db.Create(&add).Error)
	hr := model.SysRole{Code: "hr", Name: "人事", DataScope: model.DataScopeDept, Menus: []model.SysMenu{menu, add}}
	must(db.Create(&hr).Error)
	person := func(name string, vasi bool, roles ...model.SysRole) *model.SysUser {
		t.Helper()
		u := &model.SysUser{Username: name, Nickname: name, Roles: roles, Status: 1}
		if vasi {
			u.IDSource = model.IDSourceVasi
		}
		must(db.Create(u).Error)
		return u
	}
	admin := person("admin", false, super)
	hrAdmin := person("hr", false, hr)
	must(db.Model(hrAdmin).Update("dept_id", dept.ID).Error)
	boss := person("boss", false)
	vasi := person("vasi-hashed", true)
	other := person("new", true)
	blocked := person("outside-directory", true)
	legacy := person("legacy", false)
	must(db.Model(vasi).Update("leader_id", boss.ID).Error)
	ctx := context.Background()
	svc := NewEmployeeService()
	form := func(no string, u *uint) *CreateEmployeeRequest {
		return &CreateEmployeeRequest{EmpNo: no, Name: "员工", DepartmentID: dept.ID, PositionID: pos.ID, UserID: u}
	}
	if _, _, err := svc.PendingVasiAccounts(ctx, legacy.ID, 1, 20, ""); err == nil {
		t.Fatal("ordinary account listed pending employees")
	}
	draft, err := svc.Create(ctx, form("A", nil), admin.ID)
	must(err)
	draft2, err := svc.Create(ctx, form("B", nil), admin.ID)
	must(err)
	t.Setenv("VASI_DIRECTORY_ENABLED", "true")
	must(db.Exec("INSERT INTO oa_vasi_directory_member VALUES (?,?,?,?),(?,?,?,?)", vasi.ID, repository.VasiDirectoryScope(), "zhang.san", "张三", other.ID, repository.VasiDirectoryScope(), "li.si", "李四").Error)
	rows, n, err := svc.PendingVasiAccounts(ctx, hrAdmin.ID, 1, 20, "zhang")
	must(err)
	if n != 1 || rows[0].ID != vasi.ID || rows[0].Nickname != "张三" || rows[0].Username != "zhang.san" || *rows[0].LeaderID != boss.ID {
		t.Fatalf("unexpected pending result %+v", rows)
	}
	if _, err := svc.Create(ctx, form("C", &blocked.ID), admin.ID); err == nil {
		t.Fatal("bound user missing membership")
	}
	if _, err := svc.Create(ctx, form("C", &admin.ID), hrAdmin.ID); err == nil {
		t.Fatal("HR role modified protected account")
	}
	if _, err := svc.BindVasiAccount(ctx, draft.ID, BindVasiEmployeeRequest{UserID: vasi.ID, DepartmentID: &dept2.ID, PositionID: &pos2.ID}, hrAdmin.ID); err == nil {
		t.Fatal("HR reassigned employee outside authorized department")
	}
	linked, err := svc.BindVasiAccount(ctx, draft.ID, BindVasiEmployeeRequest{UserID: vasi.ID}, hrAdmin.ID)
	must(err)
	if *linked.LeaderID != boss.ID || *linked.UserID != vasi.ID {
		t.Fatal("lost manually assigned supervisor")
	}
	account, err := repository.NewUserRepo().GetByID(ctx, vasi.ID)
	must(err)
	if account.DeptID == nil || *account.DeptID != dept.ID {
		t.Fatal("department did not propagate")
	}
	if _, err := svc.BindVasiAccount(ctx, draft2.ID, BindVasiEmployeeRequest{UserID: vasi.ID}, admin.ID); err == nil {
		t.Fatal("created duplicate active employee")
	}
	if _, err := svc.BindVasiAccount(ctx, draft.ID, BindVasiEmployeeRequest{UserID: other.ID}, admin.ID); err == nil {
		t.Fatal("replaced occupied employee")
	}
	_, n, err = svc.PendingVasiAccounts(ctx, admin.ID, 1, 20, "zhang")
	must(err)
	if n != 0 {
		t.Fatal("bound account still pending")
	}
	var update UpdateEmployeeRequest
	must(json.Unmarshal([]byte(`{"emp_no":"A","name":"changed","department_id":1,"position_id":1,"status":1}`), &update))
	must(db.Model(vasi).Update("dept_id", nil).Error)
	must(svc.Update(ctx, draft.ID, &update, hrAdmin.ID))
	account, err = repository.NewUserRepo().GetByID(ctx, vasi.ID)
	must(err)
	if account.DeptID == nil || *account.DeptID != dept.ID {
		t.Fatal("failed to repair legacy missing account department")
	}
	linked, err = svc.GetByID(ctx, draft.ID)
	must(err)
	if linked.UserID == nil || *linked.UserID != vasi.ID || *linked.LeaderID != boss.ID {
		t.Fatal("legacy omitted fields cleared account/leader")
	}
	must(db.Model(boss).Update("leader_id", vasi.ID).Error)
	update.LeaderID = &boss.ID
	if err := svc.Update(ctx, draft.ID, &update, admin.ID); err == nil {
		t.Fatal("allowed leadership cycle")
	}
	must(db.Model(boss).Update("leader_id", nil).Error)
	must(db.Model(boss).Update("status", 0).Error)
	if err := svc.Update(ctx, draft.ID, &update, admin.ID); err == nil {
		t.Fatal("assigned disabled leader")
	}
	zero := uint(0)
	update.LeaderID = &zero
	update.DepartmentID = dept2.ID
	update.PositionID = pos2.ID
	must(svc.Update(ctx, draft.ID, &update, admin.ID))
	account, err = repository.NewUserRepo().GetByID(ctx, vasi.ID)
	must(err)
	if *account.DeptID != dept2.ID || account.LeaderID != nil {
		t.Fatal("department or explicit supervisor clear not synchronized")
	}
	update.Status = hrm.EmployeeStatusLeft
	update.LeaderID = nil
	must(svc.Update(ctx, draft.ID, &update, admin.ID))
	_, n, err = svc.PendingVasiAccounts(ctx, admin.ID, 1, 20, "zhang")
	must(err)
	if n != 1 {
		t.Fatal("former employee cannot rejoin")
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, no := range []string{"C1", "C2"} {
		wg.Add(1)
		go func(n string) { defer wg.Done(); _, e := svc.Create(ctx, form(n, &vasi.ID), admin.ID); results <- e }(no)
	}
	wg.Wait()
	close(results)
	ok := 0
	for err := range results {
		if err == nil {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("concurrent binding successes %d", ok)
	}
}
