package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	mall "qzt-go-server/internal/model/mall"
	psimodel "qzt-go-server/internal/model/psi"
	psisvc "qzt-go-server/internal/module/psi/service"
	"qzt-go-server/internal/repository"
	mallrepo "qzt-go-server/internal/repository/mall"
	psirepo "qzt-go-server/internal/repository/psi"
	"qzt-go-server/pkg/xlogger"
)

// order_lifecycle.go 商城订单生命周期(P-M1):统一支付落账/取消/发货/确认收货/
// 超时关单/自动确认。
// 状态机: 1待支付 →(支付)→ 2已支付 →(发货)→ 3已发货 →(确认收货/7天自动)→ 4已完成;
//        1待支付 →(买家取消/管理员取消)→ 5已取消;1待支付 →(30分钟超时)→ 6已关闭。
// PSI 销售单在支付成功后生成(原下单时生成的逻辑随状态机升级迁移至此)。

// PayChannelOffline 线下收款登记通道(管理员后台登记线下收款时使用)。
const PayChannelOffline int8 = 4

// autoConfirmDays 发货后自动确认收货阈值(天)。(P-M5 进系统设置)
const autoConfirmDays = 7

// OrderLifecycleService 商城订单生命周期服务。
type OrderLifecycleService struct {
	orderRepo      *mallrepo.OrderRepo
	itemRepo       *mallrepo.ItemRepo
	trackRepo      *mallrepo.TrackRepo
	payRepo        *mallrepo.PaymentRepo
	userCouponRepo *mallrepo.UserCouponRepo
	whRepo         *psirepo.WarehouseRepo
	salesRepo      *psirepo.SalesOrderRepo
	salesSvc       *psisvc.SalesService
}

// NewOrderLifecycleService 构造。
func NewOrderLifecycleService() *OrderLifecycleService {
	return &OrderLifecycleService{
		orderRepo:      mallrepo.NewOrderRepo(),
		itemRepo:       mallrepo.NewItemRepo(),
		trackRepo:      mallrepo.NewTrackRepo(),
		payRepo:        mallrepo.NewPaymentRepo(),
		userCouponRepo: mallrepo.NewUserCouponRepo(),
		whRepo:         psirepo.NewWarehouseRepo(),
		salesRepo:      psirepo.NewSalesOrderRepo(),
		salesSvc:       psisvc.NewSalesService(),
	}
}

// PayResult 支付结果。
type PayResult struct {
	OrderNo     string `json:"order_no"`
	Status      int8   `json:"status"`
	StatusLabel string `json:"status_label"`
}

// MyOrderDTO 买家订单列表项(订单本体+状态中文+明细)。
type MyOrderDTO struct {
	mall.MallOrder
	StatusLabel string               `json:"status_label"`
	Items       []mall.MallOrderItem `json:"items"`
}

// MyOrderDetailDTO 买家订单详情(含轨迹与支付单历史)。
type MyOrderDetailDTO struct {
	MyOrderDTO
	Tracks   []mall.MallOrderTrack `json:"tracks"`
	Payments []mall.MallPayment    `json:"payments"`
}

// ── 行锁读取 ──

// lockOrderByNo 行锁读订单(SELECT ... FOR UPDATE);事务内调用才真正持锁,
// 事务外作为快照读兜底,并发安全由 TransitionStatus 条件更新保证。
func (l *OrderLifecycleService) lockOrderByNo(ctx context.Context, orderNo string) (*mall.MallOrder, error) {
	var o mall.MallOrder
	if err := repository.DBFrom(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("order_no = ?", orderNo).First(&o).Error; err != nil {
		return nil, repository.NotFoundOr(err, "订单不存在")
	}
	return &o, nil
}

// lockOrderByID 行锁按主键读订单(同上)。
func (l *OrderLifecycleService) lockOrderByID(ctx context.Context, id uint) (*mall.MallOrder, error) {
	var o mall.MallOrder
	if err := repository.DBFrom(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", id).First(&o).Error; err != nil {
		return nil, repository.NotFoundOr(err, "订单不存在")
	}
	return &o, nil
}

// checkOrderOwner 归属校验:匿名单(user_id=0)凭订单号即可操作;
// 登录买家的订单仅本人可操作。
func checkOrderOwner(order *mall.MallOrder, buyerID uint) error {
	if order.UserID != 0 && order.UserID != buyerID {
		return errors.New("无权操作该订单")
	}
	return nil
}

// ── 支付落账 ──

// MarkOrderPaid 统一支付成功落账:各支付通道(模拟/微信/余额/线下登记)在支付单
// 标记成功后调用,事务内完成订单状态流转+支付通道/时间落库+轨迹;
// 事务成功后在事务外 best-effort 生成 PSI 销售单。重复调用幂等安全。
func (l *OrderLifecycleService) MarkOrderPaid(ctx context.Context, orderNo string, channel int8, tradeNo string) error {
	err := repository.Transaction(ctx, func(ctx context.Context) error {
		var order mall.MallOrder
		if err := repository.DBFrom(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("order_no = ?", orderNo).First(&order).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("订单不存在")
			}
			return err
		}
		// 幂等:已按同一通道落账的重复通知直接跳过
		if order.Status == mall.OrderStatusPaid && order.PayChannel == channel {
			return nil
		}
		if order.Status != mall.OrderStatusPending {
			return errors.New("订单当前状态不可支付")
		}
		ok, err := l.orderRepo.TransitionStatus(ctx, order.ID, mall.OrderStatusPending, mall.OrderStatusPaid)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("订单状态已变化,请刷新后重试")
		}
		if err := repository.DBFrom(ctx).Model(&mall.MallOrder{}).
			Where("id = ?", order.ID).
			Updates(map[string]any{"pay_channel": channel, "pay_at": time.Now()}).Error; err != nil {
			return err
		}
		return l.trackRepo.Append(ctx, orderNo, "支付成功,等待发货")
	})
	if err != nil {
		return err
	}
	// PSI 销售单生成(独立小事务,best-effort:失败记日志不阻断支付链,后台可补生成)
	l.ensureSalesOrder(ctx, orderNo, 0)
	return nil
}

// PayMock 模拟支付(公开演示通道):匿名单(user_id=0)凭订单号即可支付,
// 登录买家的订单仅本人可支付。先查自愈窗口(已有成功支付单则直接补流转),
// 否则创建模拟支付单→标记成功→统一落账。
func (l *OrderLifecycleService) PayMock(ctx context.Context, orderNo string, buyerID uint) (*PayResult, error) {
	order, err := l.lockOrderByNo(ctx, orderNo)
	if err != nil {
		return nil, err
	}
	if err := checkOrderOwner(order, buyerID); err != nil {
		return nil, err
	}
	if !order.Payable() {
		return nil, errors.New("订单当前状态不可支付")
	}
	// 自愈窗口:回调与模拟支付并发时可能已有成功支付单,直接补流转
	payments, err := l.payRepo.ListByOrderNo(ctx, orderNo)
	if err != nil {
		return nil, err
	}
	for _, p := range payments {
		if p.Status == mall.PaymentStatusSuccess {
			if err := l.MarkOrderPaid(ctx, orderNo, p.Channel, p.TradeNo); err != nil {
				return nil, err
			}
			return l.payResult(orderNo), nil
		}
	}
	// 创建模拟支付单并落账
	paymentNo := genOrderNo("MP")
	tradeNo := "MOCK-" + paymentNo
	if err := l.payRepo.Create(ctx, &mall.MallPayment{
		PaymentNo: paymentNo,
		OrderNo:   orderNo,
		Channel:   mall.PayChannelMock,
		Amount:    order.TotalAmount,
		Status:    mall.PaymentStatusPending,
		TradeNo:   tradeNo,
	}); err != nil {
		return nil, err
	}
	if _, err := l.payRepo.MarkPaid(ctx, paymentNo, tradeNo); err != nil {
		return nil, err
	}
	if err := l.MarkOrderPaid(ctx, orderNo, mall.PayChannelMock, tradeNo); err != nil {
		return nil, err
	}
	return l.payResult(orderNo), nil
}

// payResult 支付成功结果视图。
func (l *OrderLifecycleService) payResult(orderNo string) *PayResult {
	return &PayResult{
		OrderNo:     orderNo,
		Status:      mall.OrderStatusPaid,
		StatusLabel: OrderStatusLabel(mall.OrderStatusPaid),
	}
}

// AdminMarkPaid 管理员线下收款登记:创建线下通道支付单并统一落账。
func (l *OrderLifecycleService) AdminMarkPaid(ctx context.Context, id uint) error {
	order, err := l.lockOrderByID(ctx, id)
	if err != nil {
		return err
	}
	if !order.Payable() {
		return errors.New("订单当前状态不可支付")
	}
	tradeNo := "OFFLINE-" + order.OrderNo
	paymentNo := genOrderNo("MP")
	if err := l.payRepo.Create(ctx, &mall.MallPayment{
		PaymentNo: paymentNo,
		OrderNo:   order.OrderNo,
		Channel:   PayChannelOffline,
		Amount:    order.TotalAmount,
		Status:    mall.PaymentStatusPending,
		TradeNo:   tradeNo,
	}); err != nil {
		return err
	}
	if _, err := l.payRepo.MarkPaid(ctx, paymentNo, tradeNo); err != nil {
		return err
	}
	return l.MarkOrderPaid(ctx, order.OrderNo, PayChannelOffline, tradeNo)
}

// ── 取消 ──

// BuyerCancel 买家取消待支付订单:条件流转→落原因→回退券→轨迹;
// 已支付订单不允许在此取消(走售后)。
func (l *OrderLifecycleService) BuyerCancel(ctx context.Context, orderNo string, buyerID uint, reason string) error {
	order, err := l.lockOrderByNo(ctx, orderNo)
	if err != nil {
		return err
	}
	if err := checkOrderOwner(order, buyerID); err != nil {
		return err
	}
	if !order.Payable() {
		return errors.New("订单当前状态不可取消,已支付订单请走售后")
	}
	return l.cancelOrder(ctx, order, reason, "买家取消", "买家取消订单")
}

// AdminCancel 管理员取消待支付订单(按订单 ID)。
func (l *OrderLifecycleService) AdminCancel(ctx context.Context, id uint, reason string) error {
	order, err := l.lockOrderByID(ctx, id)
	if err != nil {
		return err
	}
	if !order.Payable() {
		return errors.New("订单当前状态不可取消,已支付订单请走售后")
	}
	return l.cancelOrder(ctx, order, reason, "管理员取消", "管理员取消订单")
}

// cancelOrder 取消待支付订单公共实现(事务内):
// 条件流转 → 落取消原因 → 回退核销券 → 防御性关闭历史遗留的草稿态 PSI 销售单 → 轨迹。
// reason 为空时取 defaultReason。
func (l *OrderLifecycleService) cancelOrder(ctx context.Context, order *mall.MallOrder, reason, defaultReason, trackText string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = defaultReason
	}
	return repository.Transaction(ctx, func(ctx context.Context) error {
		ok, err := l.orderRepo.TransitionStatus(ctx, order.ID, mall.OrderStatusPending, mall.OrderStatusCancelled)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("订单状态已变化,请刷新后重试")
		}
		if err := repository.DBFrom(ctx).Model(&mall.MallOrder{}).
			Where("id = ?", order.ID).
			Update("close_reason", reason).Error; err != nil {
			return err
		}
		// 回退核销券(仅「已使用+核销单号为该单」命中,幂等安全)
		if order.CouponNo != "" {
			if _, err := l.userCouponRepo.Release(ctx, order.CouponNo, order.OrderNo); err != nil {
				return err
			}
		}
		// 防御性:历史数据在支付前已生成 PSI 销售单(新链路只在支付后生成),
		// 草稿态需同步关闭(已出库的保留,由仓库侧处理退货)
		if order.PsiOrderID != nil {
			if so, err := l.salesRepo.GetByID(ctx, *order.PsiOrderID); err == nil && so.Status == psimodel.SalesStatusDraft {
				so.Status = psimodel.SalesStatusClosed
				if err := l.salesRepo.Update(ctx, so); err != nil {
					return err
				}
			}
		}
		return l.trackRepo.Append(ctx, order.OrderNo, trackText)
	})
}

// ── 发货/收货 ──

// ShipOrder 管理员发货:校验物流公司与单号 → 已支付→已发货 → 落物流信息与发货时间 → 轨迹。
func (l *OrderLifecycleService) ShipOrder(ctx context.Context, id uint, company, trackingNo string) error {
	company = strings.TrimSpace(company)
	trackingNo = strings.TrimSpace(trackingNo)
	if company == "" || trackingNo == "" {
		return errors.New("物流公司与物流单号不能为空")
	}
	if len(company) > 64 || len(trackingNo) > 64 {
		return errors.New("物流公司/单号长度不能超过 64")
	}
	order, err := l.lockOrderByID(ctx, id)
	if err != nil {
		return err
	}
	if order.Status != mall.OrderStatusPaid {
		return errors.New("仅已支付订单可发货")
	}
	return repository.Transaction(ctx, func(ctx context.Context) error {
		ok, err := l.orderRepo.TransitionStatus(ctx, order.ID, mall.OrderStatusPaid, mall.OrderStatusShipped)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("订单状态已变化,请刷新后重试")
		}
		if err := repository.DBFrom(ctx).Model(&mall.MallOrder{}).
			Where("id = ?", order.ID).
			Updates(map[string]any{
				"shipping_company": company,
				"tracking_no":      trackingNo,
				"ship_at":          time.Now(),
			}).Error; err != nil {
			return err
		}
		return l.trackRepo.Append(ctx, order.OrderNo, fmt.Sprintf("已发货:%s %s", company, trackingNo))
	})
}

// ConfirmReceive 买家确认收货:已发货→已完成,落完成时间与轨迹。
func (l *OrderLifecycleService) ConfirmReceive(ctx context.Context, orderNo string, buyerID uint) error {
	order, err := l.lockOrderByNo(ctx, orderNo)
	if err != nil {
		return err
	}
	if err := checkOrderOwner(order, buyerID); err != nil {
		return err
	}
	if order.Status != mall.OrderStatusShipped {
		return errors.New("仅已发货订单可确认收货")
	}
	return repository.Transaction(ctx, func(ctx context.Context) error {
		ok, err := l.orderRepo.TransitionStatus(ctx, order.ID, mall.OrderStatusShipped, mall.OrderStatusFinished)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("订单状态已变化,请刷新后重试")
		}
		if err := repository.DBFrom(ctx).Model(&mall.MallOrder{}).
			Where("id = ?", order.ID).
			Update("complete_at", time.Now()).Error; err != nil {
			return err
		}
		return l.trackRepo.Append(ctx, order.OrderNo, "买家确认收货,订单完成")
	})
}

// ── 定时任务(worker) ──

// CloseExpiredOrders 超时关单:扫描已过支付截止的待支付订单,逐单条件流转为已关闭
// (未命中说明并发已支付,跳过),落原因+回退券+轨迹。返回本次关闭数。
func (l *OrderLifecycleService) CloseExpiredOrders(ctx context.Context) (int, error) {
	orders, err := l.orderRepo.ListExpired(ctx, time.Now(), 100)
	if err != nil {
		return 0, err
	}
	closed := 0
	for i := range orders {
		hit, err := l.closeExpiredOne(ctx, &orders[i])
		if err != nil {
			xlogger.ErrorfCtx(ctx, "订单 %s 超时关单失败: %v", orders[i].OrderNo, err)
			continue
		}
		if hit {
			closed++
		}
	}
	xlogger.InfofCtx(ctx, "商城超时关单:扫描 %d 单,关闭 %d 单", len(orders), closed)
	return closed, nil
}

// closeExpiredOne 单单超时关闭(事务内:条件流转 → 落原因 → 回退核销券 → 轨迹)。
// 返回是否本次命中关闭(并发已支付/已取消时条件流转未命中,false)。
func (l *OrderLifecycleService) closeExpiredOne(ctx context.Context, order *mall.MallOrder) (bool, error) {
	hit := false
	err := repository.Transaction(ctx, func(ctx context.Context) error {
		ok, err := l.orderRepo.TransitionStatus(ctx, order.ID, mall.OrderStatusPending, mall.OrderStatusClosed)
		if err != nil {
			return err
		}
		if !ok {
			return nil // 并发已支付/已取消,跳过
		}
		hit = true
		if err := repository.DBFrom(ctx).Model(&mall.MallOrder{}).
			Where("id = ?", order.ID).
			Update("close_reason", "超时未支付,系统自动关闭").Error; err != nil {
			return err
		}
		if order.CouponNo != "" {
			if _, err := l.userCouponRepo.Release(ctx, order.CouponNo, order.OrderNo); err != nil {
				return err
			}
		}
		return l.trackRepo.Append(ctx, order.OrderNo, "超时未支付,订单自动关闭")
	})
	if err != nil {
		return false, err
	}
	return hit, nil
}

// LazyCloseIfExpired 查询懒关闭(公开查单/买家查单入口调用):待支付且已过支付截止的
// 单即时关闭,与超时关单 worker(job33)互为双保险。best-effort:任何失败仅记日志,
// 不阻断查询主链,兜底仍由 worker 扫描。
func (l *OrderLifecycleService) LazyCloseIfExpired(ctx context.Context, orderNo string) {
	order, err := l.orderRepo.GetOne(ctx, &repository.QueryOptions{Where: map[string]any{"order_no": orderNo}})
	if err != nil || order.ID == 0 {
		return
	}
	if order.Status != mall.OrderStatusPending || order.ExpireAt == nil || !order.ExpireAt.Before(time.Now()) {
		return
	}
	if _, err := l.closeExpiredOne(ctx, order); err != nil {
		xlogger.ErrorfCtx(ctx, "订单 %s 查询懒关闭失败(交由 worker 兜底): %v", orderNo, err)
	}
}

// AutoConfirmShipped 自动确认收货:扫描发货超阈值(默认 7 天)的订单,
// 逐单条件流转为已完成并落完成时间与轨迹。返回本次完成数。
func (l *OrderLifecycleService) AutoConfirmShipped(ctx context.Context) (int, error) {
	orders, err := l.orderRepo.ListShippedOverdue(ctx, time.Now().AddDate(0, 0, -autoConfirmDays), 100)
	if err != nil {
		return 0, err
	}
	finished := 0
	for i := range orders {
		order := &orders[i]
		hit := false
		err := repository.Transaction(ctx, func(ctx context.Context) error {
			ok, err := l.orderRepo.TransitionStatus(ctx, order.ID, mall.OrderStatusShipped, mall.OrderStatusFinished)
			if err != nil {
				return err
			}
			if !ok {
				return nil // 并发已确认/已取消,跳过
			}
			hit = true
			if err := repository.DBFrom(ctx).Model(&mall.MallOrder{}).
				Where("id = ?", order.ID).
				Update("complete_at", time.Now()).Error; err != nil {
				return err
			}
			return l.trackRepo.Append(ctx, order.OrderNo,
				fmt.Sprintf("发货超%d天,自动确认收货", autoConfirmDays))
		})
		if err != nil {
			xlogger.ErrorfCtx(ctx, "订单 %s 自动确认收货失败: %v", order.OrderNo, err)
			continue
		}
		if hit {
			finished++
		}
	}
	xlogger.InfofCtx(ctx, "商城自动确认收货:扫描 %d 单,完成 %d 单", len(orders), finished)
	return finished, nil
}

// ── 买家侧查询 ──

// MyOrders 买家订单分页(可按状态筛选,新单靠前),批量带明细。
func (l *OrderLifecycleService) MyOrders(ctx context.Context, buyerID uint, page, pageSize int, status *int8) ([]MyOrderDTO, int64, error) {
	q := &repository.QueryOptions{
		Where: map[string]any{"user_id": buyerID},
		Order: []string{"id DESC"},
	}
	if status != nil && *status > 0 {
		q.Where["status"] = *status
	}
	list, total, err := l.orderRepo.PageList(ctx, page, pageSize, q)
	if err != nil {
		return nil, 0, err
	}
	dtos := make([]MyOrderDTO, 0, len(list))
	if len(list) == 0 {
		return dtos, total, nil
	}
	// 批量查明细,按订单分组
	orderIDs := make([]uint, 0, len(list))
	for _, o := range list {
		orderIDs = append(orderIDs, o.ID)
	}
	items, err := l.itemRepo.List(ctx, &repository.QueryOptions{
		Conds: []repository.Cond{{Query: "order_id IN ?", Args: []any{orderIDs}}},
		Order: []string{"id ASC"},
	})
	if err != nil {
		return nil, 0, err
	}
	itemsByOrder := make(map[uint][]mall.MallOrderItem, len(list))
	for _, it := range items {
		itemsByOrder[it.OrderID] = append(itemsByOrder[it.OrderID], it)
	}
	for _, o := range list {
		its := itemsByOrder[o.ID]
		if its == nil {
			its = []mall.MallOrderItem{}
		}
		dtos = append(dtos, MyOrderDTO{
			MallOrder:   o,
			StatusLabel: OrderStatusLabel(o.Status),
			Items:       its,
		})
	}
	return dtos, total, nil
}

// MyOrderDetail 买家订单详情(归属校验:按订单号+买家ID查询,查不到即不存在);
// 附明细、轨迹与支付单历史。
func (l *OrderLifecycleService) MyOrderDetail(ctx context.Context, orderNo string, buyerID uint) (*MyOrderDetailDTO, error) {
	l.LazyCloseIfExpired(ctx, orderNo)
	order, err := l.orderRepo.GetOne(ctx, &repository.QueryOptions{
		Where: map[string]any{"order_no": orderNo, "user_id": buyerID},
	})
	if err != nil {
		return nil, repository.NotFoundOr(err, "订单不存在")
	}
	items, err := l.itemRepo.ListByOrder(ctx, order.ID)
	if err != nil {
		return nil, err
	}
	tracks, err := l.trackRepo.ListByOrderNo(ctx, order.OrderNo)
	if err != nil {
		return nil, err
	}
	payments, err := l.payRepo.ListByOrderNo(ctx, order.OrderNo)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []mall.MallOrderItem{}
	}
	if tracks == nil {
		tracks = []mall.MallOrderTrack{}
	}
	if payments == nil {
		payments = []mall.MallPayment{}
	}
	return &MyOrderDetailDTO{
		MyOrderDTO: MyOrderDTO{
			MallOrder:   *order,
			StatusLabel: OrderStatusLabel(order.Status),
			Items:       items,
		},
		Tracks:   tracks,
		Payments: payments,
	}, nil
}

// ListTracks 管理侧按订单 ID 查轨迹。
func (l *OrderLifecycleService) ListTracks(ctx context.Context, id uint) ([]mall.MallOrderTrack, error) {
	order, err := l.orderRepo.GetByID(ctx, id)
	if err != nil {
		return nil, repository.NotFoundOr(err, "订单不存在")
	}
	return l.trackRepo.ListByOrderNo(ctx, order.OrderNo)
}

// ── PSI 销售单联动 ──

// ensureSalesOrder 支付成功后生成 PSI 销售单(自 tryGenerateSalesOrder 迁移):
// 按订单号查订单+明细 → 取仓库(warehouseID=0 时取默认仓库)→ 复用
// psisvc.SalesService.Create 建单 → 回写 psi_order_id(先赋值再仅更新该列)。
// 无默认仓库/无客户关联/明细为空/建单失败一律 false+日志,不阻断支付链;
// 后台可经 GenerateSalesOrder 手动补生成。已生成过时幂等返回 true。
func (l *OrderLifecycleService) ensureSalesOrder(ctx context.Context, orderNo string, warehouseID uint) bool {
	order, err := l.orderRepo.GetOne(ctx, &repository.QueryOptions{
		Where: map[string]any{"order_no": orderNo},
	})
	if err != nil {
		xlogger.ErrorfCtx(ctx, "生成销售单失败,订单 %s 不存在: %v", orderNo, err)
		return false
	}
	if order.PsiOrderID != nil {
		return true // 已生成过,幂等
	}
	if order.CustomerID == nil {
		xlogger.ErrorfCtx(ctx, "订单 %s 无客户关联,跳过销售单生成", orderNo)
		return false
	}
	items, err := l.itemRepo.ListByOrder(ctx, order.ID)
	if err != nil {
		xlogger.ErrorfCtx(ctx, "订单 %s 查询明细失败: %v", orderNo, err)
		return false
	}
	if len(items) == 0 {
		xlogger.ErrorfCtx(ctx, "订单 %s 无明细,跳过销售单生成", orderNo)
		return false
	}
	if warehouseID == 0 {
		wh, err := l.whRepo.GetOne(ctx, &repository.QueryOptions{
			Where: map[string]any{"is_default": 1, "status": 1},
		})
		if err != nil {
			xlogger.ErrorfCtx(ctx, "订单 %s 无可用默认仓库,跳过销售单生成: %v", orderNo, err)
			return false
		}
		warehouseID = wh.ID
	}
	salesItems := make([]psisvc.SalesOrderItemRequest, 0, len(items))
	for _, it := range items {
		salesItems = append(salesItems, psisvc.SalesOrderItemRequest{
			ProductID: it.ProductID, SkuID: it.SkuID, Quantity: it.Quantity, UnitPrice: it.UnitPrice,
		})
	}
	salesOrder, err := l.salesSvc.Create(ctx, &psisvc.CreateSalesOrderRequest{
		CustomerID:     *order.CustomerID,
		WarehouseID:    warehouseID,
		OrderDate:      time.Now().Format("2006-01-02"),
		DiscountAmount: order.DiscountAmount, // 优惠券抵扣同步到 PSI 销售单
		Remark:         fmt.Sprintf("商城订单 %s(%s %s)", orderNo, order.ContactName, order.ContactPhone),
		Items:          salesItems,
	}, nil)
	if err != nil {
		xlogger.ErrorfCtx(ctx, "订单 %s 生成销售单失败: %v", orderNo, err)
		return false
	}
	// 先赋值再 Update:BaseRepo.Update 按 struct 非零值更新,仅更新关联列
	order.PsiOrderID = &salesOrder.ID
	if err := l.orderRepo.Update(ctx, order, "psi_order_id"); err != nil {
		xlogger.ErrorfCtx(ctx, "订单 %s 回写销售单关联失败: %v", orderNo, err)
		return false
	}
	return true
}

// GenerateSalesOrder 管理侧手动补生成 PSI 销售单(支付成功后无默认仓库的订单,
// 后台选仓库补生成):已生成过/未支付/无明细均拒绝。
func (l *OrderLifecycleService) GenerateSalesOrder(ctx context.Context, id uint, warehouseID uint) (string, error) {
	order, err := l.orderRepo.GetByID(ctx, id)
	if err != nil {
		return "", repository.NotFoundOr(err, "订单不存在")
	}
	if order.PsiOrderID != nil {
		return "", errors.New("订单已生成销售单")
	}
	if order.Status != mall.OrderStatusPaid && order.Status != mall.OrderStatusShipped && order.Status != mall.OrderStatusFinished {
		return "", errors.New("订单支付后才可生成销售单")
	}
	items, err := l.itemRepo.ListByOrder(ctx, id)
	if err != nil {
		return "", err
	}
	if len(items) == 0 {
		return "", errors.New("订单无明细")
	}
	if !l.ensureSalesOrder(ctx, order.OrderNo, warehouseID) {
		return "", errors.New("生成销售单失败(请确认客户关联与仓库有效)")
	}
	// 回读销售单号(ensureSalesOrder 内部已回写关联)
	updated, err := l.orderRepo.GetByID(ctx, id)
	if err == nil && updated.PsiOrderID != nil {
		if so, err := l.salesRepo.GetByID(ctx, *updated.PsiOrderID); err == nil {
			return so.OrderNo, nil
		}
	}
	return "", nil
}
