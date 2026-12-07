package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"
	"qzt-go-server/internal/app"
	"qzt-go-server/internal/repository"
)

type vasiDirectory struct {
	issuer, api, tenant, role, clientID, secret string
	interval                                    time.Duration
	client                                      *http.Client
}
type directoryUser struct {
	ID                     string              `json:"id"`
	Username               string              `json:"username"`
	FirstName              string              `json:"firstName"`
	LastName               string              `json:"lastName"`
	Enabled                bool                `json:"enabled"`
	Attributes             map[string][]string `json:"attributes"`
	ServiceAccountClientID string              `json:"serviceAccountClientId"`
}

func loadVasiDirectory() (*vasiDirectory, error) {
	issuer := strings.TrimRight(os.Getenv("VASI_OIDC_ISSUER"), "/")
	u, err := url.Parse(issuer)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" ||
		(u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"))) {
		return nil, errors.New("Vasi 目录需要有效的 HTTPS issuer")
	}
	prefix, realm, ok := strings.Cut(u.Path, "/realms/")
	if !ok || realm == "" || strings.Contains(realm, "/") || realm == "." || realm == ".." {
		return nil, errors.New("Vasi issuer 缺少 realm")
	}
	if strings.TrimRight(os.Getenv("VASI_DIRECTORY_ISSUER"), "/") != issuer {
		return nil, errors.New("Vasi 目录 Secret 的 issuer 与 OA 登录 issuer 不匹配")
	}
	u.Path = prefix + "/admin/realms/" + realm
	d := &vasiDirectory{issuer: issuer, api: u.String(), tenant: os.Getenv("VASI_DIRECTORY_TENANT"), role: os.Getenv("VASI_OIDC_ROLE"),
		clientID: os.Getenv("VASI_DIRECTORY_CLIENT_ID"), secret: os.Getenv("VASI_DIRECTORY_CLIENT_SECRET"), interval: 5 * time.Minute,
		client: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if d.role == "" || !regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`).MatchString(d.tenant) || d.clientID == "" || d.secret == "" || d.clientID == os.Getenv("VASI_OIDC_CLIENT_ID") {
		return nil, errors.New("请配置站点租户、应用成员角色和独立的目录客户端")
	}
	if raw := os.Getenv("VASI_DIRECTORY_INTERVAL"); raw != "" {
		d.interval, err = time.ParseDuration(raw)
		if err != nil || d.interval <= 0 {
			return nil, errors.New("Vasi 目录同步间隔必须为正数时长")
		}
	}
	return d, nil
}

// StartVasiDirectory performs one scan at startup, then schedules the next after the previous scan finishes.
// Shutdown cancels any outstanding directory request before the database is closed.
func StartVasiDirectory() (func(), error) {
	if !repository.VasiDirectoryEnabled() {
		return func() {}, nil
	}
	d, err := loadVasiDirectory()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			n, err := d.sync(ctx)
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				app.Log.Warnf("Vasi 目录同步失败，保留上次名单: %v", err)
			} else {
				app.Log.Infof("Vasi 目录同步完成，当前 OA 成员 %d 人", n)
			}
			timer := time.NewTimer(d.interval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
	}()
	return func() { cancel(); <-done }, nil
}

func (d *vasiDirectory) read(ctx context.Context, client *http.Client, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.api+path, nil)
	if err != nil {
		return errors.New("目录请求地址无效")
	}
	res, err := client.Do(req)
	if err != nil {
		return errors.New("目录请求失败，请检查 TLS、网络及服务账号凭据")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("目录 API 返回 HTTP %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, (8<<20)+1))
	if err != nil || len(body) > 8<<20 || json.Unmarshal(body, out) != nil {
		return errors.New("目录响应无效")
	}
	return nil
}

func (d *vasiDirectory) sync(ctx context.Context) (int, error) {
	cfg := clientcredentials.Config{ClientID: d.clientID, ClientSecret: d.secret, TokenURL: d.issuer + "/protocol/openid-connect/token", AuthStyle: oauth2.AuthStyleInParams}
	source := cfg.TokenSource(context.WithValue(ctx, oauth2.HTTPClient, d.client))
	client := *d.client
	client.Transport = &oauth2.Transport{Base: d.client.Transport, Source: source}
	const size = 100
	members := make(map[string]repository.VasiDirectoryMember)
	seen := make(map[string]bool)
	for first := 0; ; {
		query := url.Values{"first": {fmt.Sprint(first)}, "max": {fmt.Sprint(size)}, "enabled": {"true"}, "briefRepresentation": {"false"}, "q": {"tenant:" + d.tenant}}
		var page []directoryUser
		if err := d.read(ctx, &client, "/users?"+query.Encode(), &page); err != nil {
			return 0, err
		}
		if page == nil {
			return 0, errors.New("目录成员列表格式错误")
		}
		for _, u := range page {
			if u.ID == "" || seen[u.ID] {
				return 0, errors.New("目录分页出现重复或缺失的身份标识，下轮重新扫描")
			}
			seen[u.ID] = true
			tenants := u.Attributes["tenant"]
			_, temporary := u.Attributes["is_temporary_admin"]
			if !u.Enabled || len(tenants) != 1 || tenants[0] != d.tenant || temporary || u.ServiceAccountClientID != "" || strings.HasPrefix(u.Username, "service-account-") {
				continue
			}
			if u.ID == "" || u.ID == "." || u.ID == ".." || strings.TrimSpace(u.Username) == "" {
				return 0, errors.New("目录成员缺少有效的身份标识")
			}
			var roles []struct {
				Name string `json:"name"`
			}
			if err := d.read(ctx, &client, "/users/"+url.PathEscape(u.ID)+"/role-mappings/realm/composite", &roles); err != nil {
				return 0, err
			}
			if roles == nil {
				return 0, errors.New("目录角色列表格式错误")
			}
			for _, r := range roles {
				if r.Name == d.role {
					name := strings.TrimSpace(strings.Join([]string{u.FirstName, u.LastName}, " "))
					if name == "" {
						name = u.Username
					}
					members[u.ID] = repository.VasiDirectoryMember{Username: u.Username, DisplayName: name}
					break
				}
			}
		}
		if len(page) == 0 {
			break
		}
		first += len(page)
	}
	// Reconcile only once all pages and role checks have completed. Local accounts,
	// existing passwords, manually disabled accounts and HR records are never replaced.
	scope := repository.VasiDirectoryScope()
	count := 0
	err := repository.Transaction(ctx, func(tx context.Context) error {
		db := repository.DBFrom(tx)
		rows := make([]repository.VasiDirectoryMember, 0, len(members))
		for subject, member := range members {
			user, err := ResolveVasiUser(tx, d.issuer, subject, member.DisplayName)
			if errors.Is(err, ErrVasiAccountUnavailable) {
				continue
			}
			if err != nil {
				return err
			}
			member.UserID = user.ID
			member.ScopeHash = scope
			rows = append(rows, member)
		}
		if err := db.Where("1=1").Delete(&repository.VasiDirectoryMember{}).Error; err != nil {
			return err
		}
		if len(rows) > 0 {
			if err := db.CreateInBatches(rows, 250).Error; err != nil {
				return err
			}
		}
		count = len(rows)
		return nil
	})
	return count, err
}
