package mall

import (
	"context"
	"time"

	"qzt-go-server/internal/model/mall"
	"qzt-go-server/internal/repository"
)

// order.go 商城订单仓储(嵌泛型基座,事务经 context 传递)。

// OrderRepo 商城订单仓储。
type OrderRepo struct {
	repository.BaseRepo[mall.MallOrder]
}

// NewOrderRepo 构造。
func NewOrderRepo() *OrderRepo { return &OrderRepo{} }

// ItemRepo 商城订单明细仓储。
type ItemRepo struct {
	repository.BaseRepo[mall.MallOrderItem]
}

// NewItemRepo 构造。
func NewItemRepo() *ItemRepo { return &ItemRepo{} }

// ListByOrder 按订单取明细。
func (r *ItemRepo) ListByOrder(ctx context.Context, orderID uint) ([]mall.MallOrderItem, error) {
	return r.List(ctx, &repository.QueryOptions{
		Where: map[string]any{"order_id": orderID},
		Order: []string{"id ASC"},
	})
}

// ListExpired 待支付且已过支付截止的订单(超时关单扫描,走 idx_status_expire)。
func (r *OrderRepo) ListExpired(ctx context.Context, before time.Time, limit int) ([]mall.MallOrder, error) {
	var orders []mall.MallOrder
	err := repository.DBFrom(ctx).
		Where("status = ? AND expire_at IS NOT NULL AND expire_at < ?", mall.OrderStatusPending, before).
		Order("id ASC").Limit(limit).Find(&orders).Error
	return orders, err
}

// ListShippedOverdue 已发货且早于 before 发货的订单(自动确认收货扫描)。
func (r *OrderRepo) ListShippedOverdue(ctx context.Context, before time.Time, limit int) ([]mall.MallOrder, error) {
	var orders []mall.MallOrder
	err := repository.DBFrom(ctx).
		Where("status = ? AND ship_at IS NOT NULL AND ship_at < ?", mall.OrderStatusShipped, before).
		Order("id ASC").Limit(limit).Find(&orders).Error
	return orders, err
}

// TransitionStatus 条件状态流转:仅当前状态匹配才更新,RowsAffected=1 才算流转成功
// (worker 与用户操作并发的乐观锁)。
func (r *OrderRepo) TransitionStatus(ctx context.Context, id uint, from, to int8) (bool, error) {
	res := repository.DBFrom(ctx).Model(&mall.MallOrder{}).
		Where("id = ? AND status = ?", id, from).
		Update("status", to)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}
