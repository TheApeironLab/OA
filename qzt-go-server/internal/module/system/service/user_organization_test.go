package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	hrm "qzt-go-server/internal/model/hrm"
)

func TestUserUpdatePreservesHROrganization(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(env.db.AutoMigrate(&hrm.HrmEmployee{}))
	env.seedRole(t, 8, "employee", "员工")
	env.seedRole(t, 9, "reviewer", "审批人")
	employee := env.seedUser(t, 20, "member", 1, 8)
	leader := env.seedUser(t, 21, "leader", 1, 8)
	next := env.seedUser(t, 22, "next", 1, 8)
	must(env.db.Model(employee).Updates(map[string]any{"dept_id": 4, "leader_id": leader.ID}).Error)
	archive := hrm.HrmEmployee{EmpNo: "01", Name: "成员", UserID: &employee.ID, DepartmentID: 4, PositionID: 7, Status: hrm.EmployeeStatusRegular}
	must(env.db.Create(&archive).Error)
	svc := NewUserService()
	apply := func(input string) error {
		var q UpdateUserRequest
		must(json.Unmarshal([]byte(input), &q))
		return svc.Update(ctx, employee.ID, &q)
	}
	check := func(dept, boss uint) {
		t.Helper()
		user, err := svc.GetByID(ctx, employee.ID)
		must(err)
		var currentDept, currentBoss uint
		if user.DeptID != nil {
			currentDept = *user.DeptID
		}
		if user.LeaderID != nil {
			currentBoss = *user.LeaderID
		}
		if currentDept != dept || currentBoss != boss {
			t.Fatalf("dept=%d leader=%d; expected dept=%d leader=%d", currentDept, currentBoss, dept, boss)
		}
	}
	must(apply(`{"role_ids":[9],"nickname":"新昵称"}`))
	check(4, leader.ID)
	for _, input := range []string{`{"dept_id":null,"leader_id":null}`, `{"dept_id":8}`, `{"dept_id":0}`} {
		if err := apply(input); err == nil || !strings.Contains(err.Error(), "员工档案") {
			t.Fatalf("linked department accepted %s: %v", input, err)
		}
		check(4, leader.ID)
	}
	must(apply(`{"dept_id":4,"leader_id":22}`))
	check(4, next.ID)
	if err := apply(`{"leader_id":20}`); err == nil {
		t.Fatal("assigned self as supervisor")
	}
	must(apply(`{"leader_id":null}`))
	check(4, 0)
	// A previously fetched profile cannot restore stale organization columns.
	stale, err := svc.GetByID(ctx, employee.ID)
	must(err)
	must(apply(`{"leader_id":21}`))
	stale.Nickname = "另一个个人资料请求"
	must(svc.userRepo.Update(ctx, stale))
	check(4, leader.ID)
	// An unlinked (or retired-only) identity can still be organized in system users.
	must(env.db.Model(&archive).Update("status", hrm.EmployeeStatusLeft).Error)
	must(apply(`{"dept_id":8}`))
	check(8, leader.ID)
	must(apply(`{"dept_id":null,"leader_id":0}`))
	check(0, 0)
}
