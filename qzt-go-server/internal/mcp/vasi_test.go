package mcp_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
	"golang.org/x/oauth2"
	"gorm.io/gorm"

	"qzt-go-server/internal/app"
	"qzt-go-server/internal/mcp"
	"qzt-go-server/internal/model"
	"qzt-go-server/internal/module/system/handler"
	"qzt-go-server/internal/module/system/service"
	xjwt "qzt-go-server/pkg/xauth/jwt"
)

const testSite = "https://oa.example.internal"
const testVasi = "/prod-api/system/auth/vasi/"

// A local, ephemeral issuer. Only the generated test key signs responses.
func setupVasi(t *testing.T) (string, func(jwt.MapClaims) string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var issuer string
	sign := func(extra jwt.MapClaims) string {
		now := time.Now().Unix()
		c := jwt.MapClaims{"iss": issuer, "aud": "oa-test", "azp": "oa-agent", "tenant": "local", "roles": []string{"qzt-user"}, "typ": "Bearer", "sub": "staff-1", "iat": now, "exp": now + 280}
		for k, v := range extra {
			c[k] = v
		}
		raw, err := jwt.NewWithClaims(jwt.SigningMethodRS256, c).SignedString(key)
		if err != nil {
			panic(err)
		}
		return raw
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(gin.H{"issuer": issuer, "authorization_endpoint": issuer + "/auth", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/protocol/openid-connect/certs"})
	})
	mux.HandleFunc("/protocol/openid-connect/certs", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(gin.H{"keys": []gin.H{{"kty": "RSA", "n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": "AQAB", "alg": "RS256"}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(gin.H{"access_token": "test", "token_type": "Bearer", "id_token": sign(jwt.MapClaims{"typ": "ID", "nonce": r.FormValue("code")})})
	})
	idp := httptest.NewTLSServer(mux)
	issuer = idp.URL
	old := http.DefaultTransport
	http.DefaultTransport = idp.Client().Transport
	t.Cleanup(func() { idp.Close(); http.DefaultTransport = old })
	for k, v := range map[string]string{"QZT_APEIRON_PILOT": "1", "VASI_OIDC_CLIENT_ID": "oa-test", "VASI_OIDC_CLIENT_SECRET": "fixture", "VASI_OIDC_ISSUER": issuer,
		"VASI_OIDC_ROLE": "qzt-user", "VASI_OIDC_TENANT": "local", "VASI_BEARER_CLIENT_IDS": "oa-agent", "VASI_DIRECTORY_ENABLED": "false", "PUBLIC_URL": testSite} {
		t.Setenv(k, v)
	}
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	previous := app.DB
	app.DB = db
	t.Cleanup(func() { app.DB = previous; conn.Close() })
	if err = db.AutoMigrate(&model.SysUser{}); err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&model.SysUser{ID: 1, Username: "local"}).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&model.SysRole{Name: "员工", Code: "employee", Status: 1}).Error; err != nil {
		t.Fatal(err)
	}
	return issuer, sign
}

func TestVasiAgent(t *testing.T) {
	issuer, sign := setupVasi(t)
	router := gin.New()
	mcp.StartMCP(router)
	statusOf := func(raw string) int {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"jsonrpc":"2.0","method":"tools/list","params":{},"id":1}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", "Bearer "+raw)
		router.ServeHTTP(w, req)
		return w.Code
	}
	for _, bad := range []jwt.MapClaims{
		{"aud": "apeiron"}, {"iss": "another"}, {"azp": "browser"}, {"typ": "ID"}, {"tenant": "other"}, {"sub": ""},
		{"roles": []string{"admin"}}, {"roles": nil}, {"exp": time.Now().Unix() - 1}, {"exp": time.Now().Unix() + 900}, {"iat": nil}, {"nbf": time.Now().Unix() + 30},
	} {
		if status := statusOf(sign(bad)); status == 200 {
			t.Fatalf("accepted invalid claims %v", bad)
		}
	}
	token := sign(nil)
	if status := statusOf(token + "x"); status == 200 {
		t.Fatal("accepted bad signature")
	}
	if status := statusOf(token); status != 200 {
		t.Fatalf("identity status %d", status)
	}
	var user model.SysUser
	if err := app.DB.Preload("Roles").Where("id_source=?", model.IDSourceVasi).First(&user).Error; err != nil || len(user.Roles) != 1 || user.Roles[0].Code != "employee" {
		t.Fatal("invalid account mapping")
	}
	browser, err := service.ResolveVasiLogin(t.Context(), issuer, "staff-1", "")
	if err != nil || browser.ID != user.ID {
		t.Fatal("different browser identity")
	}
	if bin := os.Getenv("OA_CLI_BIN"); bin != "" {
		router := gin.New()
		mcp.StartMCP(router)
		srv := httptest.NewServer(router)
		defer srv.Close()
		path := filepath.Join(t.TempDir(), "access-token")
		call := func(value string) error {
			if err := os.WriteFile(path, []byte(value), 0600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(bin, "tools")
			cmd.Env = append(os.Environ(), "OA_API_URL="+srv.URL+"/mcp", "OA_TOKEN_FILE="+path, "OA_API_KEY=qzt_unrelated")
			out, err := cmd.CombinedOutput()
			if strings.Contains(string(out), token) || (err == nil && !strings.Contains(string(out), "oa_expense_list")) {
				t.Fatal("invalid CLI response")
			}
			return err
		}
		if call(token) != nil || call(sign(jwt.MapClaims{"tenant": "other"})) == nil || call(token) != nil {
			t.Fatal("file rotation or rejection failed")
		}
	}
	if err := app.DB.Model(&user).Update("status", 0).Error; err != nil {
		t.Fatal(err)
	}
	if status := statusOf(token); status != 403 {
		t.Fatalf("disabled status %d", status)
	}
}

func TestVasiBrowserCLI(t *testing.T) {
	addr := os.Getenv("OA_TEST_REDIS")
	if !strings.HasPrefix(addr, "127.0.0.1:") {
		t.Skip("set OA_TEST_REDIS to disposable loopback Redis")
	}
	setupVasi(t)
	t.Setenv("VASI_EMBED_ORIGINS", "https://apeiron.example.internal")
	t.Setenv("VASI_EMBED_APP_ID", "qzt")
	mgr, err := xjwt.NewJwtManager(&xjwt.Config{JwtSecret: strings.Repeat("x", 32), Issuer: testSite, AccessExpirationTime: time.Hour, RefreshExpirationTime: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	previous := app.JwtManager
	app.JwtManager = mgr
	defer func() { app.JwtManager = previous }()
	prev := app.Redis
	app.Redis = redis.NewClient(&redis.Options{Addr: addr})
	defer func() { app.Redis.Close(); app.Redis = prev }()
	r := gin.New()
	handler.RegisterVasiAuth(r.Group("/prod-api/system"))
	mcp.StartMCP(r)
	request := func(method, path, body, bearer string, cookie *http.Cookie) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, testSite+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Origin", testSite)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		r.ServeHTTP(w, req)
		return w
	}
	verifier, state := oauth2.GenerateVerifier(), oauth2.GenerateVerifier()
	path := testVasi + "cli/start?state=" + state + "&code_challenge=" + oauth2.S256ChallengeFromVerifier(verifier) + "&port="
	if request("GET", path+"80", "", "", nil).Code != 400 {
		t.Fatal("invalid port")
	}
	start := request("GET", path+"54321", "", "", nil)
	auth, err := start.Result().Location()
	if err != nil {
		t.Fatal(err)
	}
	query := auth.Query()
	callback := testVasi + "callback?code=" + query.Get("nonce") + "&state=" + query.Get("state")
	result := request("GET", callback, "", "", start.Result().Cookies()[0])
	_, link, ok := strings.Cut(result.Body.String(), `href="`)
	if !ok {
		t.Fatalf("missing consent link, status %d", result.Code)
	}
	href, _, _ := strings.Cut(link, `"`)
	local, err := url.Parse(strings.ReplaceAll(href, "&amp;", "&"))
	if err != nil || local.Host != "127.0.0.1:54321" || local.Query().Get("state") != state {
		t.Fatal("incorrect return binding")
	}
	exchange := func(v string) *httptest.ResponseRecorder {
		body := fmt.Sprintf(`{"code":%q,"code_verifier":%q}`, local.Query().Get("code"), v)
		return request("POST", testVasi+"cli/exchange", body, "", nil)
	}
	if exchange(oauth2.GenerateVerifier()).Code != 401 {
		t.Fatal("wrong PKCE verifier accepted")
	}
	var reply struct {
		Token string `json:"access_token"`
	}
	if json.Unmarshal(exchange(verifier).Body.Bytes(), &reply) != nil || reply.Token == "" {
		t.Fatal("exchange failed")
	}
	if exchange(verifier).Code != 401 {
		t.Fatal("code reuse")
	}
	list := func() int {
		return request("POST", "/mcp", `{"jsonrpc":"2.0","method":"tools/list","params":{},"id":1}`, reply.Token, nil).Code
	}
	if list() != 200 {
		t.Fatal("session not accepted")
	}
	if request("POST", testVasi+"cli/logout", "", reply.Token, nil).Code != 204 || list() != 401 {
		t.Fatal("session not revoked")
	}
	t.Run("embed", func(t *testing.T) {
		body := fmt.Sprintf(`{"expected_identity":{"v":1,"iss":%q,"tenant":"local","sub":"staff-1"},"embed":{"presentation":"embedded","intent":"open","parent_origin":"https://apeiron.example.internal","parent_path":"/app/apps/qzt","launch_id":"f52a98da-13db-47a4-b9ec-58642405f082","return_path":null}}`, os.Getenv("VASI_OIDC_ISSUER"))
		post := func(data string, cookie *http.Cookie) *httptest.ResponseRecorder {
			return request("POST", testVasi+"embed/start", data, "", cookie)
		}
		for _, bad := range []string{strings.Replace(body, "apeiron.example", "other.example", 1), strings.Replace(body, `"v":1`, `"v":1,"extra":1`, 1)} {
			if !strings.Contains(post(bad, nil).Body.String(), "INVALID_APP_CONTEXT") {
				t.Fatal("invalid parent or fields")
			}
		}
		login := func(data string, silent bool) *httptest.ResponseRecorder {
			start := post(data, nil)
			var response struct {
				URL string `json:"authorization_url"`
			}
			if json.Unmarshal(start.Body.Bytes(), &response) != nil || response.URL == "" {
				t.Fatal("missing redirect")
			}
			u, err := url.Parse(response.URL)
			if err != nil || (u.Query().Get("prompt") == "none") != silent {
				t.Fatal("incorrect prompt")
			}
			return request("GET", testVasi+"callback?code="+u.Query().Get("nonce")+"&state="+u.Query().Get("state"), "", "", start.Result().Cookies()[0])
		}
		if !strings.Contains(login(strings.Replace(body, "staff-1", "staff-2", 1), true).Header().Get("Location"), "APP_IDENTITY_MISMATCH") {
			t.Fatal("wrong account")
		}
		done := login(body, true)
		cookies := done.Result().Cookies()
		if len(cookies) != 2 || !cookies[1].HttpOnly || !cookies[1].Secure {
			t.Fatal("missing grant")
		}
		if !strings.Contains(post(body, cookies[1]).Body.String(), `"status":"ready"`) {
			t.Fatal("not ready")
		}
		if strings.Contains(post(body, cookies[1]).Body.String(), `"status":"ready"`) {
			t.Fatal("replayed grant")
		}
		reconnect := strings.NewReplacer("embedded", "top_level", `"open"`, `"reconnect"`).Replace(body)
		if !strings.HasPrefix(login(reconnect, false).Header().Get("Location"), "https://apeiron.example.internal/app/apps/qzt?app_resume=") {
			t.Fatal("failed to resume")
		}
	})
}
