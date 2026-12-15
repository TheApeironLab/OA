package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"qzt-go-server/internal/app"
	"qzt-go-server/internal/model"
	"qzt-go-server/internal/repository"
)

var ErrVasiAccountUnavailable = errors.New("OA 账号不可用")

func vasiExternalID(issuer, subject string) string {
	identity := sha256.Sum256([]byte(issuer + "\x00" + subject))
	return hex.EncodeToString(identity[:])
}

func ResolveVasiLogin(ctx context.Context, issuer, subject, displayName string) (*model.SysUser, error) {
	if !repository.VasiDirectoryEnabled() {
		return ResolveVasiUser(ctx, issuer, subject, displayName)
	}
	user, err := repository.NewUserRepo().GetVasiIdentity(ctx, vasiExternalID(issuer, subject))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrVasiAccountUnavailable
	}
	if err != nil {
		return nil, err
	}
	ok, err := repository.VasiMemberAllowed(ctx, user)
	if err != nil {
		return nil, err
	}
	if !ok || user.ID == RootAccountID {
		return nil, ErrVasiAccountUnavailable
	}
	return user, nil
}

func ResolveVasiUser(ctx context.Context, issuer, subject, displayName string) (*model.SysUser, error) {
	externalID := vasiExternalID(issuer, subject)
	repo := repository.NewUserRepo()
	user, err := repo.GetVasiIdentity(ctx, externalID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		name := []rune(strings.TrimSpace(displayName))
		if len(name) > 64 {
			name = name[:64]
		}
		user = &model.SysUser{
			Username:   "vasi-" + externalID[:40],
			Nickname:   string(name),
			Password:   "!",
			Status:     1,
			IDSource:   model.IDSourceVasi,
			ExternalID: externalID,
		}
		err = repository.Transaction(ctx, func(ctx context.Context) error {
			role, err := repository.NewRoleRepo().GetByCode(ctx, "employee")
			if err != nil {
				return err
			}
			if role.Status != 1 {
				return errors.New("员工角色已停用")
			}
			if err := repo.Create(ctx, user); err != nil {
				return err
			}
			return repo.SetRoles(ctx, user.ID, []uint{role.ID})
		})
		// The unique username also serializes two first logins for one subject.
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			user, err = repo.GetVasiIdentity(ctx, externalID)
		}
	}
	if err != nil {
		return nil, err
	}
	if user.Status != 1 || user.ID == RootAccountID || user.DeletedAt.Valid {
		return nil, ErrVasiAccountUnavailable
	}
	return user, nil
}

func IssueVasiSession(ctx context.Context, userID uint) (*LoginResponse, error) {
	user, err := repository.NewUserRepo().GetForAuthentication(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user.Status != 1 || user.ID == RootAccountID || user.IDSource != model.IDSourceVasi {
		return nil, ErrVasiAccountUnavailable
	}
	token, expires, err := app.JwtManager.GenerateAccessSession(int32(user.ID), user.Username, user.TokenVersion, time.Hour)
	if err != nil {
		return nil, err
	}
	return &LoginResponse{
		AccessToken: token, AccessExpire: expires.Unix(),
		UserID: user.ID, Username: user.Username, Nickname: user.Nickname,
	}, nil
}
