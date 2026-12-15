package repository

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"strings"

	"gorm.io/gorm"
	"qzt-go-server/internal/model"
)

type VasiDirectoryMember struct {
	UserID      uint `gorm:"primaryKey;autoIncrement:false"`
	ScopeHash   string
	Username    string
	DisplayName string
}

func (VasiDirectoryMember) TableName() string { return "oa_vasi_directory_member" }

func VasiDirectoryEnabled() bool { return os.Getenv("VASI_DIRECTORY_ENABLED") == "true" }

// A previous membership snapshot must not authorize access after a site switches tenants, issuers or application roles.
func VasiDirectoryScope() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.TrimRight(os.Getenv("VASI_OIDC_ISSUER"), "/")+"\x00"+os.Getenv("VASI_DIRECTORY_TENANT")+"\x00"+os.Getenv("VASI_OIDC_ROLE"))))
}
func VasiMemberAllowed(ctx context.Context, user *model.SysUser) (bool, error) {
	if user == nil || user.Status != 1 || user.DeletedAt.Valid {
		return false, nil
	}
	if !VasiDirectoryEnabled() || user.IDSource != model.IDSourceVasi {
		return true, nil
	}
	var n int64
	err := DBFrom(ctx).Model(&VasiDirectoryMember{}).Where("user_id=? AND scope_hash=?", user.ID, VasiDirectoryScope()).Count(&n).Error
	return n > 0, err
}
func (r *UserRepo) GetForAuthentication(ctx context.Context, id uint) (*model.SysUser, error) {
	user, err := r.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if VasiDirectoryEnabled() && user.IDSource == model.IDSourceVasi {
		ok, err := VasiMemberAllowed(ctx, user)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, gorm.ErrRecordNotFound
		}
	}
	return user, nil
}
