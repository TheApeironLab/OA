package mcp

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/casbin/casbin/v2"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"qzt-go-server/internal/app"
	"qzt-go-server/internal/model"
	"qzt-go-server/internal/model/approval"
	"qzt-go-server/internal/model/oa"
	"qzt-go-server/internal/pkg/cache"
	"qzt-go-server/internal/repository"
)

// Number generation uses default settings in this test.
type cliDefaults struct{ cache.Store }

func (cliDefaults) HGet(string, string) (string, error) { return "", nil }

// TestOACLI runs the real CLI against a disposable OA deployment, including
// the API key middleware, pilot tool registration and expense service.
func TestOACLI(t *testing.T) {
	bin := os.Getenv("OA_CLI_BIN")
	if bin == "" {
		t.Skip("set OA_CLI_BIN to the built oa executable")
	}
	t.Setenv("QZT_APEIRON_PILOT", "1")
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	defer cache.InitStore(cache.GetStore())
	cache.InitStore(cliDefaults{})
	prev := app.DB
	app.DB = db
	defer func() { app.DB = prev; sqlDB.Close() }()
	if err := db.AutoMigrate(&model.SysConfig{}, &model.SysUser{}, &model.SysApiKey{}, &oa.OaExpense{}, &oa.OaExpenseItem{},
		&approval.ApprovalInstance{}, &approval.ApprovalTask{}); err != nil {
		t.Fatal(err)
	}
	enforcer, err := casbin.NewEnforcer("../../config/rbac_model.conf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = enforcer.AddPolicies([][]string{
		{"employee", "/oa/expenses", "GET"}, {"employee", "/oa/expenses", "POST"},
		{"employee", "/oa/expenses/:id", "GET"}, {"employee", "/oa/expenses/:id", "PUT"},
	}); err != nil {
		t.Fatal(err)
	}
	old := app.Enforcer
	app.Enforcer = enforcer
	defer func() { app.Enforcer = old }()
	user := model.SysUser{Username: "applicant", Status: 1, Roles: []model.SysRole{{Name: "Test", Code: "employee", Status: 1}}}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	const token = "qzt_local_test_only"
	key := model.SysApiKey{UserID: user.ID, Name: "cli", KeyHash: repository.HashKey(token), Status: 1, Toolsets: "oa,approval"}
	if err := db.Create(&key).Error; err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	StartMCP(router)
	srv := httptest.NewServer(router)
	defer srv.Close()
	run := func(input string, args ...string) string {
		t.Helper()
		cmd := exec.Command(bin, args...)
		cmd.Env = append(os.Environ(), "OA_API_KEY="+token, "OA_URL="+srv.URL+"/oa/expense")
		cmd.Stdin = strings.NewReader(input)
		out, err := cmd.CombinedOutput()
		if err != nil || !json.Valid(out) {
			t.Fatalf("%v: %v %s", args, err, out)
		}
		return string(out)
	}
	if !strings.Contains(run("", "tools"), "oa_expense_create") {
		t.Fatal("missing expense tool")
	}
	run(`{"title":"电话费","expense_type":"COMMUNICATION","amount":"15.30","occur_date":"2026-01-08","items":[{"item_type":"话费","amount":"15.30","invoice_no":"TEST-01"}]}`, "expense", "create", "-")
	run(`{"title":"一月通讯费"}`, "expense", "update", "1", "-")
	if !strings.Contains(run("", "expense", "list", "--status", "none"), "一月通讯费") {
		t.Fatal("draft not found")
	}
	if !strings.Contains(run("", "expense", "get", "1"), "TEST-01") {
		t.Fatal("line item not retained")
	}
}
