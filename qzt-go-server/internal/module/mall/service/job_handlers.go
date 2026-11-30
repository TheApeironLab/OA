package service

// job_handlers.go 商城订单定时任务:超时关单 + 发货自动确认收货(P-M1)。
// 在包加载时通过 init() 注册到 enterprise 调度框架(JobHandlerRegistry),
// 由 sys_job 表中 status=1 且 bean_class 匹配的记录按 cron 表达式触发。

import (
	"context"

	entsvc "qzt-go-server/internal/module/enterprise/service"
	"qzt-go-server/pkg/xlogger"
)

// 注册的 bean_class 必须与 sys_job.bean_class 完全一致。
func init() {
	entsvc.RegisterJobHandler("mall.order.close_expired", &mallCloseExpiredJob{})
	entsvc.RegisterJobHandler("mall.order.auto_confirm", &mallAutoConfirmJob{})
}

// ── 超时关单 ──

type mallCloseExpiredJob struct{}

// Execute 扫描已过支付截止的待支付订单,批量关闭并回退优惠券。
func (h *mallCloseExpiredJob) Execute(ctx context.Context) error {
	n, err := NewOrderLifecycleService().CloseExpiredOrders(ctx)
	if err != nil {
		return err
	}
	xlogger.InfofCtx(ctx, "商城超时关单任务:关闭 %d 单", n)
	return nil
}

// ── 发货自动确认收货 ──

type mallAutoConfirmJob struct{}

// Execute 扫描发货超阈值(默认 7 天)的订单,自动确认收货完成订单。
func (h *mallAutoConfirmJob) Execute(ctx context.Context) error {
	n, err := NewOrderLifecycleService().AutoConfirmShipped(ctx)
	if err != nil {
		return err
	}
	xlogger.InfofCtx(ctx, "商城自动确认收货任务:完成 %d 单", n)
	return nil
}
