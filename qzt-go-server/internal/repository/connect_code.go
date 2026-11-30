package repository

import (
	"context"
	"time"

	"qzt-go-server/internal/model"
)

// connect_code.go MCP 连接授权码 repository。

type ConnectCodeRepo struct {
	BaseRepo[model.SysConnectCode]
}

func NewConnectCodeRepo() *ConnectCodeRepo { return &ConnectCodeRepo{} }

// GetByHash 按 hash 查询授权码(软删自动过滤)。
func (r *ConnectCodeRepo) GetByHash(ctx context.Context, codeHash string) (*model.SysConnectCode, error) {
	var code model.SysConnectCode
	err := dbFrom(ctx).Where("code_hash = ?", codeHash).First(&code).Error
	return &code, err
}

// MarkRedeemed 标记已兑换(回填时间/Key ID/兑换方 IP)。
func (r *ConnectCodeRepo) MarkRedeemed(ctx context.Context, id, keyID uint, ip string) error {
	return dbFrom(ctx).Model(&model.SysConnectCode{}).Where("id = ?", id).
		Updates(map[string]any{"redeemed_at": time.Now(), "key_id": keyID, "redeemed_ip": ip}).Error
}

// CleanExpired 硬删过期授权码(兑换时顺带清理,避免软删行累积)。
func (r *ConnectCodeRepo) CleanExpired(ctx context.Context) {
	dbFrom(ctx).Unscoped().Where("expires_at < ?", time.Now()).Delete(&model.SysConnectCode{})
}
