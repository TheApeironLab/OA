package mcp

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"

	"qzt-go-server/internal/model"
	"qzt-go-server/internal/module/system/service"
	"qzt-go-server/internal/repository"
)

// Only the OA pilot accepts app-scoped access tokens. Legacy installations
// and the unrestricted MCP server keep their API-key-only behavior.
type appVerifier struct {
	mu               sync.Mutex
	issuer, audience string
	client           *http.Client
	verifier         *oidc.IDTokenVerifier
	tenant, role     string
	clients          []string
}

func newAppVerifier() *appVerifier {
	issuer := strings.TrimRight(os.Getenv("VASI_OIDC_ISSUER"), "/")
	audience := os.Getenv("VASI_OIDC_CLIENT_ID")
	tenant := os.Getenv("VASI_OIDC_TENANT")
	role := os.Getenv("VASI_OIDC_ROLE")
	clients := strings.Fields(os.Getenv("VASI_BEARER_CLIENT_IDS"))
	u, err := url.Parse(issuer)
	if os.Getenv("QZT_APEIRON_PILOT") != "1" || err != nil || u.Scheme != "https" || u.Host == "" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" || audience == "" || role == "" || tenant == "" || len(clients) == 0 ||
		(repository.VasiDirectoryEnabled() && tenant != os.Getenv("VASI_DIRECTORY_TENANT")) {
		return nil
	}
	client := &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &appVerifier{issuer: issuer, audience: audience, client: client, tenant: tenant, role: role, clients: clients}
}

// Discover signing keys from the configured issuer only. Cache successful
// discovery and let go-oidc handle key rotation.
func (a *appVerifier) getVerifier(ctx context.Context) (*oidc.IDTokenVerifier, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.verifier == nil {
		provider, err := oidc.NewProvider(oidc.ClientContext(ctx, a.client), a.issuer)
		if err != nil {
			return nil, err
		}
		a.verifier = provider.Verifier(&oidc.Config{ClientID: a.audience, SupportedSigningAlgs: []string{"RS256"}})
	}
	return a.verifier, nil
}

func (a *appVerifier) authenticate(ctx context.Context, raw string) (*model.SysUser, int) {
	if strings.HasPrefix(raw, service.CLIPrefix) {
		user, err := service.AuthenticateCLI(ctx, raw)
		if err != nil {
			return nil, http.StatusUnauthorized
		}
		return user, 0
	}
	if a == nil || len(raw) > 16384 || strings.Count(raw, ".") != 2 {
		return nil, http.StatusUnauthorized
	}
	verifier, err := a.getVerifier(ctx)
	if err != nil {
		return nil, http.StatusServiceUnavailable
	}
	token, err := verifier.Verify(ctx, raw)
	if err != nil {
		return nil, http.StatusUnauthorized
	}
	var claims struct {
		Type      string   `json:"typ"`
		Client    string   `json:"azp"`
		Tenant    string   `json:"tenant"`
		Roles     []string `json:"roles"`
		Name      string   `json:"name"`
		NotBefore int64    `json:"nbf"`
	}
	now := time.Now()
	if token.Claims(&claims) != nil || claims.Type != "Bearer" || strings.TrimSpace(token.Subject) == "" ||
		token.IssuedAt.IsZero() || token.IssuedAt.After(now) || claims.NotBefore > now.Unix() ||
		!token.Expiry.After(now) || token.Expiry.Sub(token.IssuedAt) > 5*time.Minute ||
		!slices.Contains(a.clients, claims.Client) || claims.Tenant != a.tenant {
		return nil, http.StatusUnauthorized
	}
	if !slices.Contains(claims.Roles, a.role) {
		return nil, http.StatusForbidden
	}
	// Resolve by (issuer, subject) exactly like browser SSO. Never infer an
	// OA role from the broker's claims or issue a browser session here.
	user, err := service.ResolveVasiLogin(ctx, token.Issuer, token.Subject, claims.Name)
	if err != nil {
		return nil, http.StatusForbidden
	}
	user, err = repository.NewUserRepo().GetForAuthentication(ctx, user.ID)
	if err != nil || user.Status != 1 || user.IDSource != model.IDSourceVasi {
		return nil, http.StatusForbidden
	}
	return user, 0
}
