package handler

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"

	"qzt-go-server/internal/app"
	"qzt-go-server/internal/middleware"
	"qzt-go-server/internal/module/system/service"
	"qzt-go-server/pkg/xlogger"
	"qzt-go-server/pkg/xresponse"
)

const (
	vasiFlowTTL  = 5 * time.Minute
	vasiGrantTTL = 90 * time.Second
	vasiPath     = "/prod-api/system/auth/vasi/"
)

type VasiAuth struct {
	origins []string
	origin  string
	issuer  string
	role    string
	oauth   oauth2.Config
	client  *http.Client
	mu      sync.Mutex
	idp     *oidc.Provider
}

type vasiFlow struct {
	Nonce    string
	Verifier string
	Popup    bool
	CLI      *cliLaunch
	Embed    *embedLaunch
}

type vasiClaims struct {
	Nonce    string   `json:"nonce"`
	Roles    []string `json:"roles"`
	Tenant   string   `json:"tenant"`
	Name     string   `json:"name"`
	Username string   `json:"preferred_username"`
	Realm    struct {
		Roles []string `json:"roles"`
	} `json:"realm_access"`
}

func RegisterVasiAuth(rg *gin.RouterGroup) {
	auth := &VasiAuth{
		origin: strings.TrimRight(os.Getenv("PUBLIC_URL"), "/"),
		issuer: strings.TrimRight(os.Getenv("VASI_OIDC_ISSUER"), "/"),
		role:   os.Getenv("VASI_OIDC_ROLE"),
		client: &http.Client{
			Timeout: 8 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
	auth.oauth = oauth2.Config{
		ClientID: os.Getenv("VASI_OIDC_CLIENT_ID"), ClientSecret: os.Getenv("VASI_OIDC_CLIENT_SECRET"),
		RedirectURL: auth.origin + vasiPath + "callback", Scopes: []string{oidc.ScopeOpenID},
	}
	origin, originErr := url.Parse(auth.origin)
	issuer, issuerErr := url.Parse(auth.issuer)
	enabled := originErr == nil && issuerErr == nil && origin.Scheme == "https" &&
		origin.Host != "" && origin.User == nil && origin.Path == "" && origin.RawQuery == "" && origin.Fragment == "" &&
		issuer.Scheme == "https" && issuer.Host != "" && issuer.User == nil && issuer.RawQuery == "" && issuer.Fragment == "" &&
		auth.oauth.ClientID != "" && auth.oauth.ClientSecret != "" && auth.role != "" && app.Redis != nil

	pilot := enabled && os.Getenv("QZT_APEIRON_PILOT") == "1"
	appID := os.Getenv("VASI_EMBED_APP_ID")
	if pilot && appID != "" && os.Getenv("VASI_OIDC_TENANT") != "" {
		for _, v := range strings.Fields(os.Getenv("VASI_EMBED_ORIGINS")) {
			u, err := url.Parse(v)
			if err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && "https://"+u.Host == v {
				auth.origins = append(auth.origins, v)
			}
		}
		if len(auth.origins) > 0 {
			rg.POST("/auth/vasi/embed/start", auth.startEmbed)
		}
	}
	rg.GET("/auth/vasi/config", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		xresponse.OK(c, gin.H{"enabled": enabled, "cli_enabled": pilot, "embed_app": appID, "embed_origins": auth.origins})
	})
	if enabled {
		rg.GET("/auth/vasi/start", auth.start)
		if os.Getenv("QZT_APEIRON_PILOT") == "1" {
			rg.GET("/auth/vasi/cli/start", auth.startCLI)
			rg.POST("/auth/vasi/cli/exchange", exchangeCLI)
			rg.POST("/auth/vasi/cli/logout", logoutCLI)
		}
		rg.GET("/auth/vasi/callback", auth.callback)
		rg.POST("/auth/vasi/exchange", auth.exchange)
	}
}

func (a *VasiAuth) provider(ctx context.Context) (*oidc.Provider, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.idp == nil {
		p, err := oidc.NewProvider(ctx, a.issuer)
		if err != nil {
			return nil, err
		}
		a.idp = p
	}
	return a.idp, nil
}

func (a *VasiAuth) start(c *gin.Context) {
	a.begin(c, vasiFlow{Popup: c.Query("popup") == "1"})
}

func (a *VasiAuth) begin(c *gin.Context, flow vasiFlow) {
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	ctx := oidc.ClientContext(c.Request.Context(), a.client)

	state := oauth2.GenerateVerifier()
	flow.Nonce, flow.Verifier = oauth2.GenerateVerifier(), oauth2.GenerateVerifier()
	data, err := json.Marshal(flow)
	if err == nil {
		err = app.Redis.Set(ctx, "auth:vasi:state:"+state, data, vasiFlowTTL).Err()
	}
	if err != nil {
		a.fail(c, flow, "error")
		return
	}
	p, err := a.provider(ctx)
	if err != nil {
		xlogger.ErrorfCtx(ctx, "Vasi OIDC discovery failed")
		a.fail(c, flow, "error")
		return
	}
	// Use a host-only, Secure cookie so another subdomain cannot set one for OA.
	setVasiCookie(c, "__Host-qzt-vasi-state-"+state, state, vasiFlowTTL)
	oauth := a.oauth
	oauth.Endpoint = p.Endpoint()
	options := []oauth2.AuthCodeOption{oauth2.S256ChallengeOption(flow.Verifier), oidc.Nonce(flow.Nonce)}
	if flow.Embed != nil {
		if flow.Embed.Embed.Presentation == "embedded" {
			options = append(options, oauth2.SetAuthURLParam("prompt", "none"))
		}
		c.JSON(http.StatusOK, gin.H{"status": "authorize", "authorization_url": oauth.AuthCodeURL(state, options...)})
		return
	}
	c.Redirect(http.StatusSeeOther, oauth.AuthCodeURL(state, options...))
}

func (a *VasiAuth) callback(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	ctx := oidc.ClientContext(c.Request.Context(), a.client)
	state := c.Query("state")
	if !validVasiKey(state) {
		a.finish(c, "error", false, "")
		return
	}
	cookieName := "__Host-qzt-vasi-state-" + state
	bound, err := c.Cookie(cookieName)
	if err != nil || subtle.ConstantTimeCompare([]byte(bound), []byte(state)) != 1 {
		a.finish(c, "error", false, "")
		return
	}
	setVasiCookie(c, cookieName, "", -1)
	raw, err := app.Redis.GetDel(ctx, "auth:vasi:state:"+state).Bytes()
	var flow vasiFlow
	if err != nil || json.Unmarshal(raw, &flow) != nil {
		a.finish(c, "error", false, "")
		return
	}
	if c.Query("code") == "" {
		if flow.Embed != nil && slices.Contains([]string{"login_required", "interaction_required", "consent_required", "account_selection_required"}, c.Query("error")) {
			flow.Embed.finish(c, "APP_INTERACTION_REQUIRED")
			return
		}
		a.fail(c, flow, "error")
		return
	}
	p, err := a.provider(ctx)
	if err != nil {
		a.fail(c, flow, "error")
		return
	}
	oauth := a.oauth
	oauth.Endpoint = p.Endpoint()
	tokens, err := oauth.Exchange(ctx, c.Query("code"), oauth2.VerifierOption(flow.Verifier))
	if err != nil {
		xlogger.ErrorfCtx(ctx, "Vasi OIDC code exchange failed")
		a.fail(c, flow, "error")
		return
	}
	rawID, _ := tokens.Extra("id_token").(string)
	id, err := p.Verifier(&oidc.Config{ClientID: oauth.ClientID}).Verify(ctx, rawID)
	if err != nil {
		a.fail(c, flow, "error")
		return
	}
	var claims vasiClaims
	if id.Subject == "" || id.Claims(&claims) != nil || subtle.ConstantTimeCompare([]byte(claims.Nonce), []byte(flow.Nonce)) != 1 {
		a.fail(c, flow, "error")
		return
	}
	// Managed Vasi releases use flat claims. Keep the legacy mapper
	// only for installations that did not configure a managed tenant.
	tenant := os.Getenv("VASI_OIDC_TENANT")
	member := slices.Contains(claims.Roles, a.role)
	if tenant == "" {
		member = member || slices.Contains(claims.Realm.Roles, a.role)
	}
	if !member || (tenant != "" && claims.Tenant != tenant) {
		a.fail(c, flow, "denied")
		return
	}
	if flow.Embed != nil && (flow.Embed.Expected.Subject != id.Subject || flow.Embed.Expected.Issuer != id.Issuer ||
		flow.Embed.Expected.Tenant != claims.Tenant || !flow.Embed.valid(a.origins)) {
		flow.Embed.finish(c, "APP_IDENTITY_MISMATCH")
		return
	}
	displayName := strings.TrimSpace(claims.Name)
	if displayName == "" {
		displayName = claims.Username
	}
	user, err := service.ResolveVasiLogin(ctx, id.Issuer, id.Subject, displayName)
	if err != nil {
		status := "error"
		if errors.Is(err, service.ErrVasiAccountUnavailable) {
			status = "denied"
		} else {
			xlogger.ErrorfCtx(ctx, "Vasi OA account provisioning failed")
		}
		a.fail(c, flow, status)
		return
	}
	if flow.Embed != nil {
		flow.Embed.complete(c, user.ID, user.TokenVersion)
		return
	}
	if flow.CLI != nil {
		flow.CLI.finish(c, user)
		return
	}
	grant := oauth2.GenerateVerifier()
	if err := app.Redis.Set(ctx, "auth:vasi:grant:"+grant, user.ID, vasiGrantTTL).Err(); err != nil {
		a.fail(c, flow, "error")
		return
	}
	setVasiCookie(c, "__Host-qzt-vasi-grant-"+state, grant, vasiGrantTTL)
	a.finish(c, "ready", flow.Popup, state)
}

func (a *VasiAuth) exchange(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req struct {
		Flow string `json:"flow"`
	}
	if c.GetHeader("Origin") != a.origin || c.ShouldBindJSON(&req) != nil || !validVasiKey(req.Flow) {
		c.Status(http.StatusForbidden)
		return
	}
	cookieName := "__Host-qzt-vasi-grant-" + req.Flow
	grant, err := c.Cookie(cookieName)
	if err != nil || !validVasiKey(grant) {
		c.Status(http.StatusUnauthorized)
		return
	}
	setVasiCookie(c, cookieName, "", -1)
	ctx := c.Request.Context()
	userID, err := app.Redis.GetDel(ctx, "auth:vasi:grant:"+grant).Uint64()
	if err != nil {
		c.Status(http.StatusUnauthorized)
		return
	}
	res, err := service.IssueVasiSession(ctx, uint(userID))
	if err != nil {
		c.Status(http.StatusForbidden)
		return
	}
	middleware.RecordLogin(c, "Vasi 登录", res.UserID, res.Username, true, "")
	xresponse.OK(c, res)
}

func (a *VasiAuth) finish(c *gin.Context, status string, popup bool, flow string) {
	query := url.Values{"vasi": {status}}
	if popup {
		query.Set("popup", "1")
	}
	if flow != "" {
		query.Set("flow", flow)
	}
	c.Redirect(http.StatusSeeOther, "/login?"+query.Encode())
}

func validVasiKey(s string) bool {
	if len(s) != 43 {
		return false
	}
	_, err := base64.RawURLEncoding.DecodeString(s)
	return err == nil
}

func setVasiCookie(c *gin.Context, name, value string, ttl time.Duration) {
	c.SetSameSite(http.SameSiteLaxMode)
	seconds := int(ttl / time.Second)
	if ttl < 0 {
		seconds = -1
	}
	c.SetCookie(name, value, seconds, "/", "", true, true)
}

func (a *VasiAuth) fail(c *gin.Context, flow vasiFlow, status string) {
	if flow.Embed != nil {
		code := "OIDC_LOGIN_FAILED"
		if status == "denied" {
			code = "APP_ACCESS_DENIED"
		}
		if c.Request.Method == "POST" {
			c.JSON(http.StatusOK, gin.H{"status": "failed", "code": "IDENTITY_PROVIDER_UNAVAILABLE"})
		} else {
			flow.Embed.finish(c, code)
		}
		return
	}
	if flow.CLI != nil {
		u := flow.CLI.callback()
		u.RawQuery = url.Values{"state": {flow.CLI.State}, "error": {status}}.Encode()
		c.Redirect(http.StatusSeeOther, u.String())
		return
	}
	a.finish(c, status, flow.Popup, "")
}
