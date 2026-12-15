package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"qzt-go-server/internal/app"
	"qzt-go-server/internal/model"
	"qzt-go-server/internal/repository"
)

const CLIPrefix = "oa_cli_"
const CLISessionTTL = 15 * time.Minute

type cliIdentity struct {
	ID      uint
	Version int
}

// Scope both one-use codes and opaque sessions to this OA installation.
// Redis never holds a reusable plaintext credential.
func cliKey(kind, secret string) string {
	scope := strings.Join([]string{os.Getenv("PUBLIC_URL"), os.Getenv("VASI_OIDC_ISSUER"), os.Getenv("VASI_OIDC_CLIENT_ID"),
		os.Getenv("VASI_OIDC_TENANT"), os.Getenv("VASI_OIDC_ROLE"), secret}, "\x00")
	return fmt.Sprintf("auth:vasi:cli:%s:%x", kind, sha256.Sum256([]byte(scope)))
}

func NewCLICode(ctx context.Context, user *model.SysUser, challenge string) (string, error) {
	code := oauth2.GenerateVerifier()
	data, err := json.Marshal(cliIdentity{user.ID, user.TokenVersion})
	if err != nil {
		return "", err
	}
	return code, app.Redis.Set(ctx, cliKey("code", code+"."+challenge), data, 90*time.Second).Err()
}

func cliUser(ctx context.Context, data []byte) (*model.SysUser, error) {
	var id cliIdentity
	if json.Unmarshal(data, &id) != nil || id.ID == 0 || id.ID == RootAccountID {
		return nil, ErrVasiAccountUnavailable
	}
	user, err := repository.NewUserRepo().GetForAuthentication(ctx, id.ID)
	if err != nil || user.Status != 1 || user.IDSource != model.IDSourceVasi || user.TokenVersion != id.Version {
		return nil, ErrVasiAccountUnavailable
	}
	return user, nil
}

func ExchangeCLICode(ctx context.Context, code, verifier string) (string, error) {
	key := cliKey("code", code+"."+oauth2.S256ChallengeFromVerifier(verifier))
	data, err := app.Redis.GetDel(ctx, key).Bytes()
	if err != nil {
		return "", err
	}
	if _, err := cliUser(ctx, data); err != nil {
		return "", err
	}
	token := CLIPrefix + oauth2.GenerateVerifier()
	return token, app.Redis.Set(ctx, cliKey("session", token), data, CLISessionTTL).Err()
}

func AuthenticateCLI(ctx context.Context, token string) (*model.SysUser, error) {
	if app.Redis == nil || os.Getenv("QZT_APEIRON_PILOT") != "1" || os.Getenv("VASI_OIDC_CLIENT_SECRET") == "" ||
		len(token) != len(CLIPrefix)+43 || !strings.HasPrefix(token, CLIPrefix) {
		return nil, ErrVasiAccountUnavailable
	}
	data, err := app.Redis.Get(ctx, cliKey("session", token)).Bytes()
	if err != nil {
		return nil, err
	}
	return cliUser(ctx, data)
}

func RevokeCLI(ctx context.Context, token string) error {
	return app.Redis.Del(ctx, cliKey("session", token)).Err()
}
