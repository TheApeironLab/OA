package model

import (
	"qzt-go-server/internal/model/base"
	"qzt-go-server/pkg/xtime"
)

// connect_code.go MCP 连接授权码(WorkBuddy 等客户端 IDP 一键接入)。
// 授权码明文格式: xjc_<32位随机hex>,仅在后台个人中心生成时展示一次,DB 存 SHA256。
// 10 分钟有效、一次性:兑换成功以属主身份签发全量 API Key 并回填 redeemed_at/key_id。

// 连接授权码前缀(与 API Key 的 qzt_ 前缀区分)。
const ConnectCodePrefix = "xjc_"

// SysConnectCode MCP 连接授权码。
type SysConnectCode struct {
	ID uint `json:"id" gorm:"primaryKey"`
	// 属主用户(兑换时以其身份签发 API Key)
	UserID uint `json:"user_id" gorm:"index;not null;comment:属主用户ID"`
	// 授权码 SHA256 hash
	CodeHash string `json:"-" gorm:"size:64;uniqueIndex;not null;comment:授权码SHA256"`
	// 过期时间
	ExpiresAt xtime.NullDateTime `json:"expires_at" gorm:"type:datetime;not null;comment:过期时间"`
	// 兑换时间(零值=未兑换)
	RedeemedAt xtime.NullDateTime `json:"redeemed_at" gorm:"type:datetime;comment:兑换时间(零值=未兑换)"`
	// 兑换出的 API Key ID
	KeyID uint `json:"key_id" gorm:"default:0;comment:兑换出的API Key ID"`
	// 兑换方 IP
	RedeemedIP string `json:"redeemed_ip" gorm:"size:45;comment:兑换方IP"`
	base.BaseModel
}

func (SysConnectCode) TableName() string { return "sys_connect_code" }
