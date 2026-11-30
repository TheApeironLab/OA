package mall

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"qzt-go-server/internal/model/mall"
	"qzt-go-server/internal/repository"
)

// buyer.go 买家侧仓储:收货地址簿 + 服务端购物车 + 支付单 + 订单轨迹。

// AddressRepo 买家收货地址仓储。
type AddressRepo struct {
	repository.BaseRepo[mall.MallAddress]
}

// NewAddressRepo 构造。
func NewAddressRepo() *AddressRepo { return &AddressRepo{} }

// ListByUser 买家地址簿(默认地址置顶,新地址靠前)。
func (r *AddressRepo) ListByUser(ctx context.Context, userID uint) ([]mall.MallAddress, error) {
	return r.List(ctx, &repository.QueryOptions{
		Where: map[string]any{"user_id": userID},
		Order: []string{"is_default DESC", "id DESC"},
	})
}

// GetForUser 取本人地址(归属校验:非本人ID一律按不存在处理)。
func (r *AddressRepo) GetForUser(ctx context.Context, id, userID uint) (*mall.MallAddress, error) {
	m, err := r.GetOne(ctx, &repository.QueryOptions{
		Where: map[string]any{"id": id, "user_id": userID},
	})
	if err != nil {
		return nil, repository.NotFoundOr(err, "地址不存在")
	}
	return m, nil
}

// ClearDefault 清掉买家现有默认标记(设新默认前调用,保证每买家至多一条默认)。
func (r *AddressRepo) ClearDefault(ctx context.Context, userID uint) error {
	return repository.DBFrom(ctx).Model(&mall.MallAddress{}).
		Where("user_id = ? AND is_default = 1", userID).
		Update("is_default", 0).Error
}

// CountByUser 买家地址总数(新增前上限校验)。
func (r *AddressRepo) CountByUser(ctx context.Context, userID uint) (int64, error) {
	return r.Count(ctx, &repository.QueryOptions{
		Where: map[string]any{"user_id": userID},
	})
}

// CartRepo 服务端购物车仓储。
type CartRepo struct {
	repository.BaseRepo[mall.MallCartItem]
}

// NewCartRepo 构造。
func NewCartRepo() *CartRepo { return &CartRepo{} }

// ListByUser 买家购物车(按加入先后)。
func (r *CartRepo) ListByUser(ctx context.Context, userID uint) ([]mall.MallCartItem, error) {
	return r.List(ctx, &repository.QueryOptions{
		Where: map[string]any{"user_id": userID},
		Order: []string{"id ASC"},
	})
}

// Upsert 加入购物车:同买家同 SKU 幂等合并数量(uk_user_sku 冲突时累加),
// 首次插入走 item 本体,重复加购走 quantity 累加。
func (r *CartRepo) Upsert(ctx context.Context, item *mall.MallCartItem) error {
	return repository.DBFrom(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "user_id"}, {Name: "sku_id"}},
		DoUpdates: clause.Assignments(map[string]any{
			"quantity":   gorm.Expr("`quantity` + ?", item.Quantity),
			"updated_at": time.Now(),
		}),
	}).Create(item).Error
}

// GetForUser 取本人购物车项(归属校验:非本人ID一律按不存在处理)。
func (r *CartRepo) GetForUser(ctx context.Context, id, userID uint) (*mall.MallCartItem, error) {
	m, err := r.GetOne(ctx, &repository.QueryOptions{
		Where: map[string]any{"id": id, "user_id": userID},
	})
	if err != nil {
		return nil, repository.NotFoundOr(err, "购物车项不存在")
	}
	return m, nil
}

// Clear 清空买家购物车(下单成功后调用)。
func (r *CartRepo) Clear(ctx context.Context, userID uint) error {
	return repository.DBFrom(ctx).
		Where("user_id = ?", userID).
		Delete(&mall.MallCartItem{}).Error
}

// PaymentRepo 支付单仓储。
type PaymentRepo struct {
	repository.BaseRepo[mall.MallPayment]
}

// NewPaymentRepo 构造。
func NewPaymentRepo() *PaymentRepo { return &PaymentRepo{} }

// GetByNo 按唯一支付单号取支付单。
func (r *PaymentRepo) GetByNo(ctx context.Context, paymentNo string) (*mall.MallPayment, error) {
	m, err := r.GetOne(ctx, &repository.QueryOptions{
		Where: map[string]any{"payment_no": paymentNo},
	})
	if err != nil {
		return nil, repository.NotFoundOr(err, "支付单不存在")
	}
	return m, nil
}

// ListByOrderNo 订单的支付单历史(新到旧,含失败/退款重试链)。
func (r *PaymentRepo) ListByOrderNo(ctx context.Context, orderNo string) ([]mall.MallPayment, error) {
	return r.List(ctx, &repository.QueryOptions{
		Where: map[string]any{"order_no": orderNo},
		Order: []string{"id DESC"},
	})
}

// MarkPaid 幂等标记支付成功:仅待支付时置成功并落流水号/支付时间,
// RowsAffected=1 才算本次命中(重复回调返回 false,保证只触发一次支付成功链)。
func (r *PaymentRepo) MarkPaid(ctx context.Context, paymentNo, tradeNo string) (bool, error) {
	res := repository.DBFrom(ctx).Model(&mall.MallPayment{}).
		Where("payment_no = ? AND status = ?", paymentNo, mall.PaymentStatusPending).
		Updates(map[string]any{
			"status":   mall.PaymentStatusSuccess,
			"trade_no": tradeNo,
			"paid_at":  time.Now(),
		})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// TrackRepo 订单轨迹仓储(追加写)。
type TrackRepo struct {
	repository.BaseRepo[mall.MallOrderTrack]
}

// NewTrackRepo 构造。
func NewTrackRepo() *TrackRepo { return &TrackRepo{} }

// Append 追加一条订单轨迹。
func (r *TrackRepo) Append(ctx context.Context, orderNo, content string) error {
	return r.Create(ctx, &mall.MallOrderTrack{OrderNo: orderNo, Content: content})
}

// ListByOrderNo 订单轨迹(按发生先后)。
func (r *TrackRepo) ListByOrderNo(ctx context.Context, orderNo string) ([]mall.MallOrderTrack, error) {
	return r.List(ctx, &repository.QueryOptions{
		Where: map[string]any{"order_no": orderNo},
		Order: []string{"id ASC"},
	})
}
