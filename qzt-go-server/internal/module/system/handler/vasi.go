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
	origin string
	issuer string
	role   string
	oauth  oauth2.Config
	client *http.Client
	mu     sync.Mutex
	idp    *oidc.Provider
}

type vasiFlow struct {
	Nonce    string
	Verifier string
	Popup    bool
}

type vasiClaims struct {
	Nonce    string `json:"nonce"`
	Name     string `json:"name"`
	Username string `json:"preferred_username"`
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

	rg.GET("/auth/vasi/config", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		xresponse.OK(c, gin.H{"enabled": enabled})
	})
	if enabled {
		rg.GET("/auth/vasi/start", auth.start)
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
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	ctx := oidc.ClientContext(c.Request.Context(), a.client)
	popup := c.Query("popup") == "1"
	state := oauth2.GenerateVerifier()
	flow := vasiFlow{Nonce: oauth2.GenerateVerifier(), Verifier: oauth2.GenerateVerifier(), Popup: popup}
	data, err := json.Marshal(flow)
	if err == nil {
		err = app.Redis.Set(ctx, "auth:vasi:state:"+state, data, vasiFlowTTL).Err()
	}
	if err != nil {
		a.finish(c, "error", popup, "")
		return
	}
	p, err := a.provider(ctx)
	if err != nil {
		xlogger.ErrorfCtx(ctx, "Vasi OIDC discovery failed")
		a.finish(c, "error", popup, "")
		return
	}
	// Use a host-only, Secure cookie so another subdomain cannot set one for OA.
	setVasiCookie(c, "__Host-qzt-vasi-state-"+state, state, vasiFlowTTL)
	oauth := a.oauth
	oauth.Endpoint = p.Endpoint()
	c.Redirect(http.StatusSeeOther, oauth.AuthCodeURL(state, oauth2.S256ChallengeOption(flow.Verifier), oidc.Nonce(flow.Nonce)))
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
		a.finish(c, "error", flow.Popup, "")
		return
	}
	p, err := a.provider(ctx)
	if err != nil {
		a.finish(c, "error", flow.Popup, "")
		return
	}
	oauth := a.oauth
	oauth.Endpoint = p.Endpoint()
	tokens, err := oauth.Exchange(ctx, c.Query("code"), oauth2.VerifierOption(flow.Verifier))
	if err != nil {
		xlogger.ErrorfCtx(ctx, "Vasi OIDC code exchange failed")
		a.finish(c, "error", flow.Popup, "")
		return
	}
	rawID, _ := tokens.Extra("id_token").(string)
	id, err := p.Verifier(&oidc.Config{ClientID: oauth.ClientID}).Verify(ctx, rawID)
	if err != nil {
		a.finish(c, "error", flow.Popup, "")
		return
	}
	var claims vasiClaims
	if id.Subject == "" || id.Claims(&claims) != nil || subtle.ConstantTimeCompare([]byte(claims.Nonce), []byte(flow.Nonce)) != 1 {
		a.finish(c, "error", flow.Popup, "")
		return
	}
	if !slices.Contains(claims.Realm.Roles, a.role) {
		a.finish(c, "denied", flow.Popup, "")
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
		a.finish(c, status, flow.Popup, "")
		return
	}
	grant := oauth2.GenerateVerifier()
	if err := app.Redis.Set(ctx, "auth:vasi:grant:"+grant, user.ID, vasiGrantTTL).Err(); err != nil {
		a.finish(c, "error", flow.Popup, "")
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
