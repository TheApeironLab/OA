package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"
	"qzt-go-server/internal/app"
	"qzt-go-server/internal/module/system/service"
	"qzt-go-server/internal/repository"
)

const embedCookie = "__Host-oa-embed"

var parentPath = regexp.MustCompile(`^(/[A-Za-z0-9_-]+)?/app/apps(/[a-z][a-z0-9-]{0,63}(/[A-Za-z0-9_-]{1,128})?)?$`)
var launchID = regexp.MustCompile(`(?i)^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)

type expectedIdentity struct {
	Version int    `json:"v"`
	Issuer  string `json:"iss"`
	Subject string `json:"sub"`
	Tenant  string `json:"tenant"`
}
type embedLaunch struct {
	Expected expectedIdentity `json:"expected_identity"`
	Embed    struct {
		Presentation string          `json:"presentation"`
		Parent       string          `json:"parent_origin"`
		Path         string          `json:"parent_path"`
		ID           string          `json:"launch_id"`
		Intent       string          `json:"intent"`
		Return       json.RawMessage `json:"return_path"`
	} `json:"embed"`
}

func (l *embedLaunch) valid(origins []string) bool {
	e := l.Embed
	var path string
	if string(e.Return) != "null" && (json.Unmarshal(e.Return, &path) != nil || len(path) > 2048 || !strings.HasPrefix(path, "/") ||
		strings.HasPrefix(path, "//") || strings.ContainsAny(path, "\\\r\n")) {
		return false
	}
	return l.Expected.Version == 1 && strings.TrimSpace(l.Expected.Subject) != "" && len(l.Expected.Subject) <= 256 &&
		slices.Contains(origins, e.Parent) && parentPath.MatchString(e.Path) && launchID.MatchString(e.ID) &&
		((e.Presentation == "embedded" && e.Intent == "open") || (e.Presentation == "top_level" && e.Intent == "reconnect"))
}

func (l *embedLaunch) finish(c *gin.Context, code string) {
	e := l.Embed
	path, key := "/auth/apeiron", "launch_id"
	if e.Presentation == "top_level" {
		path, key = e.Parent+e.Path, "app_resume"
	}
	query := url.Values{key: {e.ID}}
	if code != "" {
		query.Set("error", code)
	}
	c.Redirect(http.StatusSeeOther, path+"?"+query.Encode())
}

// Isolate embedded sign-ins from the standalone SPA's localStorage. A short,
// one-use grant transfers the checked identity to a frame on the same site.
type embedGrant struct {
	Identity expectedIdentity
	Parent   string
	UserID   uint
	Version  int
}

func (l *embedLaunch) complete(c *gin.Context, id uint, version int) {
	grant := oauth2.GenerateVerifier()
	data, err := json.Marshal(embedGrant{l.Expected, l.Embed.Parent, id, version})
	if err != nil || app.Redis.Set(c.Request.Context(), "auth:vasi:embed:"+grant, data, vasiGrantTTL).Err() != nil {
		l.finish(c, "OIDC_LOGIN_FAILED")
		return
	}
	name := embedCookie
	if l.Embed.Presentation == "embedded" {
		name += "-" + l.Embed.ID
	}
	setVasiCookie(c, name, grant, vasiGrantTTL)
	l.finish(c, "")
}

func (a *VasiAuth) startEmbed(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var l embedLaunch
	d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 8192))
	d.DisallowUnknownFields()
	fail := func(code string) { c.JSON(http.StatusOK, gin.H{"status": "failed", "code": code}) }
	if c.GetHeader("Origin") != a.origin || c.ContentType() != "application/json" || d.Decode(&l) != nil || d.Decode(&struct{}{}) != io.EOF ||
		!l.valid(a.origins) {
		fail("INVALID_APP_CONTEXT")
		return
	}
	if l.Expected.Issuer != a.issuer || l.Expected.Tenant != os.Getenv("VASI_OIDC_TENANT") {
		fail("APP_IDENTITY_MISMATCH")
		return
	}
	if l.Embed.Presentation == "embedded" {
		name := embedCookie + "-" + l.Embed.ID
		raw, err := c.Cookie(name)
		// A top-level reconnect can be resumed in a freshly launched frame.
		if err != nil {
			name = embedCookie
			raw, err = c.Cookie(name)
		}
		if err == nil && validVasiKey(raw) {
			setVasiCookie(c, name, "", -time.Second)
			data, err := app.Redis.GetDel(c.Request.Context(), "auth:vasi:embed:"+raw).Bytes()
			var g embedGrant
			if err != nil || json.Unmarshal(data, &g) != nil || g.Identity != l.Expected || g.Parent != l.Embed.Parent {
				fail("APP_IDENTITY_MISMATCH")
				return
			}
			user, err := repository.NewUserRepo().GetForAuthentication(c.Request.Context(), g.UserID)
			if err != nil || user.TokenVersion != g.Version {
				fail("APP_ACCESS_DENIED")
				return
			}
			result, err := service.IssueVasiSession(c.Request.Context(), g.UserID)
			if err != nil {
				fail("APP_ACCESS_DENIED")
				return
			}
			c.JSON(http.StatusOK, gin.H{"status": "ready", "launch_id": l.Embed.ID, "session": result})
			return
		}
	}
	a.begin(c, vasiFlow{Embed: &l})
}
