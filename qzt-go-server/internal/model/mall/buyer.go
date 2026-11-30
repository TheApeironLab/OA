package mall

import (
	"time"

	"github.com/shopspring/decimal"

	"qzt-go-server/internal/model/base"
)

// buyer.go 买家侧实体:收货地址簿 + 服务端购物车 + 支付单(P-M1 地基批)。

// MallAddress 买家收货地址簿。
type MallAddress struct {
	ID uint `json:"id" gorm:"primaryKey"`
	// 买家ID(mall_user)
	UserID uint `json:"user_id" gorm:"index;not null;comment:买家ID"`
	// 收货人姓名
	ContactName string `json:"contact_name" gorm:"size:64;comment:收货人姓名"`
	// 联系电话
	ContactPhone string `json:"contact_phone" gorm:"size:30;comment:联系电话"`
	// 所在地区(省市区文本)
	Region string `json:"region" gorm:"size:128;not null;default:'';comment:所在地区"`
	// 详细地址
	Detail string `json:"detail" gorm:"size:255;comment:详细地址"`
	// 1默认地址(每买家至多一条)
	IsDefault int8 `json:"is_default" gorm:"not null;default:0;comment:1默认地址"`
	base.BaseModel
}

func (MallAddress) TableName() string { return "mall_address" }

// MallCartItem 服务端购物车(登录买家;匿名购物走前端 localStorage)。
// 价格/品名不落快照,展示时实时查商品(购物车是临时态,价格以结算为准)。
type MallCartItem struct {
	ID uint `json:"id" gorm:"primaryKey"`
	// 买家ID(mall_user)
	UserID uint `json:"user_id" gorm:"not null;uniqueIndex:uk_user_sku,priority:1;comment:买家ID"`
	// 商品ID(crm_product)
	ProductID uint `json:"product_id" gorm:"comment:商品ID"`
	// 规格SKU ID(0=单规格默认;与 UserID 联合唯一,同 SKU 合并数量)
	SkuID uint `json:"sku_id" gorm:"not null;default:0;uniqueIndex:uk_user_sku,priority:2;comment:规格SKU ID"`
	// 数量
	Quantity decimal.Decimal `json:"quantity" gorm:"type:decimal(14,3);not null;comment:数量"`
	base.BaseModel
}

func (MallCartItem) TableName() string { return "mall_cart_item" }

// 支付单状态。
const (
	PaymentStatusPending int8 = 1 // 待支付
	PaymentStatusSuccess int8 = 2 // 成功
	PaymentStatusFailed  int8 = 3 // 失败
	PaymentStatusRefund  int8 = 4 // 已退款
)

// MallPayment 支付单(统一落账:各通道创建支付单,成功后幂等标记并触发订单支付成功链)。
type MallPayment struct {
	ID uint `json:"id" gorm:"primaryKey"`
	// 支付单号(MP+日期+序号)
	PaymentNo string `json:"payment_no" gorm:"size:64;uniqueIndex:uk_payment_no;comment:支付单号"`
	// 商城订单号
	OrderNo string `json:"order_no" gorm:"size:64;index;comment:商城订单号"`
	// 通道 1模拟 2微信JSAPI 3余额
	Channel int8 `json:"channel" gorm:"not null;comment:支付通道"`
	// 支付金额(=订单应付额)
	Amount decimal.Decimal `json:"amount" gorm:"type:decimal(14,2);not null;comment:支付金额"`
	// 1待支付 2成功 3失败 4已退款
	Status int8 `json:"status" gorm:"not null;default:1;comment:1待支付 2成功 3失败 4已退款"`
	// 渠道流水号(模拟通道 MOCK 前缀)
	TradeNo string `json:"trade_no" gorm:"size:128;not null;default:'';comment:渠道流水号"`
	// 支付成功时间
	PaidAt *time.Time `json:"paid_at" gorm:"comment:支付成功时间"`
	base.BaseModel
}

func (MallPayment) TableName() string { return "mall_payment" }
