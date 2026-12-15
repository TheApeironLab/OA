package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"qzt-go-server/internal/model"
	"qzt-go-server/internal/repository"
)

func TestVasiDirectoryFullSnapshotAndLogin(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv(t, nil)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(env.db.AutoMigrate(&repository.VasiDirectoryMember{}))
	env.seedRole(t, 3, "employee", "普通员工")
	env.seedUser(t, RootAccountID, "local-admin", 1, 3)

	people := []directoryUser{
		{ID: "a", Username: "a", FirstName: "Example", LastName: "User", Enabled: true, Attributes: map[string][]string{"tenant": {"test"}}},
		{ID: "b", Username: "b", Enabled: true, Attributes: map[string][]string{"tenant": {"test"}}},
		{ID: "outsider", Username: "outsider", Enabled: true, Attributes: map[string][]string{"tenant": {"elsewhere"}}},
		{ID: "ambiguous", Username: "ambiguous", Enabled: true, Attributes: map[string][]string{"tenant": {"test", "other"}}},
		{ID: "disabled", Username: "disabled", Enabled: false, Attributes: map[string][]string{"tenant": {"test"}}},
		{ID: "service", Username: "directory", Enabled: true, ServiceAccountClientID: "automation", Attributes: map[string][]string{"tenant": {"test"}}},
		{ID: "temp", Username: "temp", Enabled: true, Attributes: map[string][]string{"tenant": {"test"}, "is_temporary_admin": {"true"}}},
	}
	failRoles := false
	firstRevoked := false
	visited := map[string]int{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/auth/realms/master/protocol/openid-connect/token" {
			if r.Method != "POST" || r.FormValue("grant_type") != "client_credentials" || r.FormValue("client_id") != "reader" || r.FormValue("client_secret") != "test-secret" {
				t.Error("incorrect token exchange")
				w.WriteHeader(401)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"access_token": "readonly", "token_type": "Bearer", "expires_in": 60})
			return
		}
		if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer readonly" {
			t.Error("incorrect directory authorization")
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/auth/admin/realms/master/users":
			q := r.URL.Query()
			if q.Get("q") != "tenant:test" || q.Get("enabled") != "true" || q.Get("briefRepresentation") != "false" {
				t.Error("missing tenant or enabled filter")
			}
			first, _ := strconv.Atoi(q.Get("first"))
			if first == 0 {
				json.NewEncoder(w).Encode(people)
			} else {
				w.Write([]byte("[]"))
			}
		case "/auth/admin/realms/master/users/a/role-mappings/realm/composite", "/auth/admin/realms/master/users/b/role-mappings/realm/composite":
			visited[r.URL.Path]++
			if failRoles && r.URL.Path == "/auth/admin/realms/master/users/b/role-mappings/realm/composite" {
				w.WriteHeader(503)
				return
			}
			if firstRevoked && r.URL.Path == "/auth/admin/realms/master/users/a/role-mappings/realm/composite" {
				w.Write([]byte("[]"))
				return
			}
			w.Write([]byte(`[{"name":"qzt-user"}]`))
		default:
			t.Errorf("unexpected directory lookup %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	issuer := srv.URL + "/auth/realms/master"
	for k, v := range map[string]string{"VASI_DIRECTORY_ENABLED": "true", "VASI_DIRECTORY_ISSUER": issuer, "VASI_OIDC_ISSUER": issuer, "VASI_DIRECTORY_TENANT": "test", "VASI_OIDC_ROLE": "qzt-user", "VASI_DIRECTORY_CLIENT_ID": "reader", "VASI_OIDC_CLIENT_ID": "browser", "VASI_DIRECTORY_CLIENT_SECRET": "test-secret"} {
		t.Setenv(k, v)
	}
	d, err := loadVasiDirectory()
	must(err)
	d.client = srv.Client()
	denied := func(sub string) {
		t.Helper()
		_, err := ResolveVasiLogin(ctx, issuer, sub, sub)
		if !errors.Is(err, ErrVasiAccountUnavailable) {
			t.Fatalf("expected denied login, got %v", err)
		}
	}
	denied("a")
	n, err := d.sync(ctx)
	must(err)
	if n != 2 {
		t.Fatalf("expected two, got %d", n)
	}
	a, err := ResolveVasiLogin(ctx, issuer, "a", "ignored")
	must(err)
	if a.Nickname != "Example User" || a.Password != "!" || a.IDSource != model.IDSourceVasi {
		t.Fatal("incorrect projected identity")
	}
	b, err := ResolveVasiLogin(ctx, issuer, "b", "b")
	must(err)
	must(env.db.Model(b).Update("nickname", "OA 定制昵称").Error)
	denied("outsider")
	denied("disabled")
	denied("unknown")
	people[0].Username = "a-updated"
	people[0].FirstName = "New"
	n, err = d.sync(ctx)
	must(err)
	if n != 2 {
		t.Fatal("duplicate projection")
	}
	var projected repository.VasiDirectoryMember
	must(env.db.First(&projected, "user_id=?", a.ID).Error)
	if projected.Username != "a-updated" || projected.DisplayName != "New User" {
		t.Fatal("directory details missing")
	}
	b2, err := ResolveVasiLogin(ctx, issuer, "b", "b")
	must(err)
	if b.ID != b2.ID || b2.Nickname != "OA 定制昵称" {
		t.Fatal("overwrote a local identity")
	}
	// Partial scans do not revoke the last known snapshot.
	firstRevoked = true
	failRoles = true
	_, err = d.sync(ctx)
	if err == nil {
		t.Fatal("expected a failed scan")
	}
	_, err = ResolveVasiLogin(ctx, issuer, "a", "a")
	must(err)
	failRoles = false
	n, err = d.sync(ctx)
	must(err)
	if n != 1 {
		t.Fatal("revoked subject remained in the directory")
	}
	denied("a")
	if _, err = repository.NewUserRepo().GetForAuthentication(ctx, a.ID); err == nil {
		t.Fatal("old OA token/API key owner remained eligible")
	}
	var rows int64
	must(env.db.Model(&model.SysUser{}).Where("id_source=?", model.IDSourceVasi).Count(&rows).Error)
	if rows != 2 {
		t.Fatal("departures deleted history or provisioned unauthorized identities")
	}
	// Local disable takes precedence when role is re-granted.
	firstRevoked = false
	must(env.db.Model(a).Update("status", 0).Error)
	n, err = d.sync(ctx)
	must(err)
	if n != 1 {
		t.Fatal("disabled account was re-enabled")
	}
	denied("a")
	// A tenant configuration change cannot reuse the old snapshot before the next good scan.
	t.Setenv("VASI_DIRECTORY_TENANT", "different")
	denied("b")
	if len(visited) != 2 {
		t.Fatal("checked roles of an out-of-scope user")
	}
}

func TestVasiDirectoryConfiguration(t *testing.T) {
	for k, v := range map[string]string{"VASI_DIRECTORY_ENABLED": "true", "VASI_DIRECTORY_ISSUER": "https://iam.example/realms/master", "VASI_OIDC_ISSUER": "https://iam.example/realms/master", "VASI_DIRECTORY_TENANT": "test", "VASI_OIDC_ROLE": "qzt-user", "VASI_DIRECTORY_CLIENT_ID": "reader", "VASI_OIDC_CLIENT_ID": "browser", "VASI_DIRECTORY_CLIENT_SECRET": "secret"} {
		t.Setenv(k, v)
	}
	d, err := loadVasiDirectory()
	if err != nil || d.api != "https://iam.example/admin/realms/master" {
		t.Fatal("invalid realm API path")
	}
	for _, ch := range []struct{ key, value string }{{"VASI_DIRECTORY_INTERVAL", "0s"}, {"VASI_DIRECTORY_ISSUER", "https://other/realms/master"}, {"VASI_DIRECTORY_CLIENT_ID", "browser"}, {"VASI_DIRECTORY_TENANT", ""}, {"VASI_OIDC_ISSUER", "http://foreign/realms/master"}} {
		t.Run(ch.key, func(t *testing.T) {
			t.Setenv(ch.key, ch.value)
			if _, err := loadVasiDirectory(); err == nil {
				t.Fatal("expected a rejected configuration")
			}
		})
	}
}
