package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/shopspring/decimal"

	crmmodel "qzt-go-server/internal/model/crm"
	mallmodel "qzt-go-server/internal/model/mall"
	psimodel "qzt-go-server/internal/model/psi"
	"qzt-go-server/internal/repository"
	crmrepo "qzt-go-server/internal/repository/crm"
	mallrepo "qzt-go-server/internal/repository/mall"
)

// buyer.go 买家侧服务:收货地址簿 + 服务端购物车。
// 与 MallService(下单/管理)分离:地址与购物车是下单前置的临时态,
// 商品口径与 PublicGoods/CreateOrder 一致(上架 crm_product + SKU 售价,
// 价格/品名不落快照,结算以服务端计价为准)。

// 地址簿约束。
const (
	// addressMaxCount 每买家地址上限
	addressMaxCount = 20
	// cartMaxQty 单 SKU 购物车数量上限(对齐下单单件 999 上限)
	cartMaxQty = 999
)

// BuyerService 买家侧服务。
type BuyerService struct {
	addrRepo *mallrepo.AddressRepo
	cartRepo *mallrepo.CartRepo
	prodRepo *crmrepo.ProductRepo
	skuRepo  *crmrepo.ProductSkuRepo
}

// NewBuyerService 构造。
func NewBuyerService() *BuyerService {
	return &BuyerService{
		addrRepo: mallrepo.NewAddressRepo(),
		cartRepo: mallrepo.NewCartRepo(),
		prodRepo: crmrepo.NewProductRepo(),
		skuRepo:  crmrepo.NewProductSkuRepo(),
	}
}

// ── 收货地址簿 ──

// AddressSaveRequest 地址新增/更新请求(更新时指针字段半增量,nil=不改)。
type AddressSaveRequest struct {
	ContactName  *string `json:"contact_name"`
	ContactPhone *string `json:"contact_phone"`
	Region       *string `json:"region"`
	Detail       *string `json:"detail"`
	IsDefault    *int8   `json:"is_default"`
}

// validateAddressInput 地址字段校验(trim/长度按字符数/手机号格式),返回清洗后的值。
func validateAddressInput(name, phone, region, detail string) (string, string, string, string, error) {
	name = strings.TrimSpace(name)
	phone = strings.TrimSpace(phone)
	region = strings.TrimSpace(region)
	detail = strings.TrimSpace(detail)
	if name == "" {
		return "", "", "", "", errors.New("收货人姓名不能为空")
	}
	if utf8.RuneCountInString(name) > 64 {
		return "", "", "", "", errors.New("收货人姓名过长")
	}
	if !phoneRegexp.MatchString(phone) {
		return "", "", "", "", errors.New("手机号格式不正确")
	}
	if utf8.RuneCountInString(region) > 128 {
		return "", "", "", "", errors.New("所在地区过长")
	}
	if detail == "" {
		return "", "", "", "", errors.New("详细地址不能为空")
	}
	if utf8.RuneCountInString(detail) > 255 {
		return "", "", "", "", errors.New("详细地址过长")
	}
	return name, phone, region, detail, nil
}

// ListAddresses 买家地址簿(默认地址置顶,新地址靠前)。
func (s *BuyerService) ListAddresses(ctx context.Context, buyerID uint) ([]mallmodel.MallAddress, error) {
	return s.addrRepo.ListByUser(ctx, buyerID)
}

// CreateAddress 新增收货地址:字段校验 → 数量上限(≤20)→ 默认标记事务互斥。
// 首个地址自动设为默认;设默认时事务内先清旧默认,插入失败整体回滚。
func (s *BuyerService) CreateAddress(ctx context.Context, buyerID uint, req *AddressSaveRequest) (*mallmodel.MallAddress, error) {
	if req == nil {
		return nil, errors.New("参数错误")
	}
	if req.ContactName == nil || req.ContactPhone == nil || req.Detail == nil {
		return nil, errors.New("收货人姓名、联系电话、详细地址为必填")
	}
	var region string
	if req.Region != nil {
		region = *req.Region
	}
	name, phone, region, detail, err := validateAddressInput(*req.ContactName, *req.ContactPhone, region, *req.Detail)
	if err != nil {
		return nil, err
	}

	count, err := s.addrRepo.CountByUser(ctx, buyerID)
	if err != nil {
		return nil, err
	}
	if count >= addressMaxCount {
		return nil, errors.New("地址数量已达上限")
	}

	addr := &mallmodel.MallAddress{
		UserID:       buyerID,
		ContactName:  name,
		ContactPhone: phone,
		Region:       region,
		Detail:       detail,
	}
	// 显式设默认 或 首个地址 → 默认
	if (req.IsDefault != nil && *req.IsDefault == 1) || count == 0 {
		addr.IsDefault = 1
	}

	err = repository.Transaction(ctx, func(ctx context.Context) error {
		if addr.IsDefault == 1 {
			if err := s.addrRepo.ClearDefault(ctx, buyerID); err != nil {
				return err
			}
		}
		return s.addrRepo.Create(ctx, addr)
	})
	if err != nil {
		return nil, err
	}
	return addr, nil
}

// UpdateAddress 更新收货地址(半增量:指针字段 nil=不改,提供的字段整体校验后写入)。
// 设为默认时事务内先清旧默认再置新,保证每买家至多一条默认。
func (s *BuyerService) UpdateAddress(ctx context.Context, buyerID, id uint, req *AddressSaveRequest) (*mallmodel.MallAddress, error) {
	if req == nil {
		return nil, errors.New("参数错误")
	}
	addr, err := s.addrRepo.GetForUser(ctx, id, buyerID)
	if err != nil {
		return nil, err
	}

	// 未提供的字段沿用现值,合并后整体校验(保证最终记录合法)
	finalName, finalPhone, finalRegion, finalDetail := addr.ContactName, addr.ContactPhone, addr.Region, addr.Detail
	if req.ContactName != nil {
		finalName = *req.ContactName
	}
	if req.ContactPhone != nil {
		finalPhone = *req.ContactPhone
	}
	if req.Region != nil {
		finalRegion = *req.Region
	}
	if req.Detail != nil {
		finalDetail = *req.Detail
	}
	name, phone, region, detail, err := validateAddressInput(finalName, finalPhone, finalRegion, finalDetail)
	if err != nil {
		return nil, err
	}

	fields := make([]string, 0, 5)
	if name != addr.ContactName {
		addr.ContactName = name
		fields = append(fields, "contact_name")
	}
	if phone != addr.ContactPhone {
		addr.ContactPhone = phone
		fields = append(fields, "contact_phone")
	}
	if region != addr.Region {
		addr.Region = region
		fields = append(fields, "region")
	}
	if detail != addr.Detail {
		addr.Detail = detail
		fields = append(fields, "detail")
	}
	setDefault := req.IsDefault != nil && *req.IsDefault == 1
	if req.IsDefault != nil {
		if setDefault {
			addr.IsDefault = 1
		} else {
			addr.IsDefault = 0
		}
		fields = append(fields, "is_default")
	}
	if len(fields) == 0 {
		return addr, nil // 无字段变更
	}

	err = repository.Transaction(ctx, func(ctx context.Context) error {
		if setDefault {
			if err := s.addrRepo.ClearDefault(ctx, buyerID); err != nil {
				return err
			}
		}
		return s.addrRepo.Update(ctx, addr, fields...)
	})
	if err != nil {
		return nil, err
	}
	return addr, nil
}

// DeleteAddress 删除收货地址(软删)。
func (s *BuyerService) DeleteAddress(ctx context.Context, buyerID, id uint) error {
	if _, err := s.addrRepo.GetForUser(ctx, id, buyerID); err != nil {
		return err
	}
	return s.addrRepo.Delete(ctx, id)
}

// SetDefault 设默认地址:事务内先清旧默认再置新,保证每买家至多一条默认。
func (s *BuyerService) SetDefault(ctx context.Context, buyerID, id uint) error {
	addr, err := s.addrRepo.GetForUser(ctx, id, buyerID)
	if err != nil {
		return err
	}
	return repository.Transaction(ctx, func(ctx context.Context) error {
		if err := s.addrRepo.ClearDefault(ctx, buyerID); err != nil {
			return err
		}
		addr.IsDefault = 1
		return s.addrRepo.Update(ctx, addr, "is_default")
	})
}

// ── 服务端购物车 ──

// CartItemDTO 购物车项视图(实时查商品,价格以结算为准)。
type CartItemDTO struct {
	ID          uint            `json:"id"`
	ProductID   uint            `json:"product_id"`
	SkuID       uint            `json:"sku_id"`
	ProductName string          `json:"product_name"`
	Spec        string          `json:"spec"`
	ImageURL    string          `json:"image_url"`
	Price       decimal.Decimal `json:"price"` // 当前 SKU 售价(未套活动价,结算以服务端计价为准)
	Quantity    decimal.Decimal `json:"quantity"`
	StockQty    decimal.Decimal `json:"stock_qty"` // 全仓库存汇总(参考)
	InStock     bool            `json:"in_stock"`
	Active      bool            `json:"active"` // 商品仍上架且 SKU 有效
	// 失效原因(Active=false 时有值,前端展示失效态)
	InactiveReason string `json:"inactive_reason"`
}

// CartAddRequest 加入购物车请求。
type CartAddRequest struct {
	ProductID uint `json:"product_id" binding:"required"`
	// 规格SKU ID(0=单规格商品自动取默认规格;多规格商品必须指定)
	SkuID    uint            `json:"sku_id"`
	Quantity decimal.Decimal `json:"quantity" binding:"required"`
}

// CartMergeItem 合并购物车单项(同 CartAddRequest,不带 binding:失败项跳过不报错)。
type CartMergeItem struct {
	ProductID uint            `json:"product_id"`
	SkuID     uint            `json:"sku_id"`
	Quantity  decimal.Decimal `json:"quantity"`
}

// MergeCartRequest 合并购物车请求(匿名购物车迁入服务端)。
type MergeCartRequest struct {
	Items []CartMergeItem `json:"items" binding:"required,min=1,max=50,dive"`
}

// stockQtyBySku 按 SKU 汇总全仓库存(psi_stock SUM group by,与 PublicGoods 同口径)。
func (s *BuyerService) stockQtyBySku(ctx context.Context, skuIDs []uint) (map[uint]decimal.Decimal, error) {
	stockBySku := make(map[uint]decimal.Decimal, len(skuIDs))
	if len(skuIDs) == 0 {
		return stockBySku, nil
	}
	type stockRow struct {
		SkuID uint
		Qty   decimal.Decimal
	}
	var rows []stockRow
	if err := repository.DBFrom(ctx).
		Table(psimodel.PsiStock{}.TableName()).
		Select("sku_id AS sku_id, SUM(quantity) AS qty").
		Where("sku_id IN ?", skuIDs).
		Group("sku_id").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		stockBySku[r.SkuID] = r.Qty
	}
	return stockBySku, nil
}

// GetCart 买家购物车视图:实时查商品/SKU/库存组装 DTO。
// 已下架商品或失效规格的项仍返回但 Active=false 并附失效原因(前端展示失效态)。
func (s *BuyerService) GetCart(ctx context.Context, buyerID uint) ([]CartItemDTO, error) {
	items, err := s.cartRepo.ListByUser(ctx, buyerID)
	if err != nil {
		return nil, err
	}
	out := make([]CartItemDTO, 0, len(items))
	if len(items) == 0 {
		return out, nil
	}

	productIDs := make([]uint, 0, len(items))
	productSeen := make(map[uint]bool, len(items))
	for _, it := range items {
		if !productSeen[it.ProductID] {
			productSeen[it.ProductID] = true
			productIDs = append(productIDs, it.ProductID)
		}
	}
	// 批查上架商品(仅命中上架状态,查不到即为失效项)
	products, err := s.prodRepo.List(ctx, &repository.QueryOptions{
		Where: map[string]any{"status": crmmodel.ProductStatusOn},
		Conds: []repository.Cond{{Query: "id IN ?", Args: []any{productIDs}}},
	})
	if err != nil {
		return nil, err
	}
	prodByID := make(map[uint]*crmmodel.CrmProduct, len(products))
	for i := range products {
		prodByID[products[i].ID] = &products[i]
	}

	// 批查规格 + 全仓库存汇总
	skus, err := s.skuRepo.ListByProducts(ctx, productIDs)
	if err != nil {
		return nil, err
	}
	skuByID := make(map[uint]*crmmodel.CrmProductSku, len(skus))
	skuIDs := make([]uint, 0, len(skus))
	for i := range skus {
		skuByID[skus[i].ID] = &skus[i]
		skuIDs = append(skuIDs, skus[i].ID)
	}
	stockBySku, err := s.stockQtyBySku(ctx, skuIDs)
	if err != nil {
		return nil, err
	}

	for _, it := range items {
		dto := CartItemDTO{
			ID: it.ID, ProductID: it.ProductID, SkuID: it.SkuID,
			Quantity: it.Quantity,
		}
		p := prodByID[it.ProductID]
		sku := skuByID[it.SkuID]
		switch {
		case p == nil:
			dto.InactiveReason = "商品已下架或不存在"
		case sku == nil:
			dto.InactiveReason = "商品规格已失效"
		default:
			dto.ProductName = p.Name
			dto.Spec = sku.Spec
			if sku.ImageURL != "" {
				dto.ImageURL = sku.ImageURL
			} else {
				dto.ImageURL = p.ImageURL
			}
			dto.Price = sku.Price
			dto.StockQty = stockBySku[sku.ID]
			dto.InStock = dto.StockQty.IsPositive()
			dto.Active = true
		}
		out = append(out, dto)
	}
	return out, nil
}

// AddToCart 加入购物车(同 SKU 幂等累加)。
func (s *BuyerService) AddToCart(ctx context.Context, buyerID uint, req *CartAddRequest) error {
	if req == nil {
		return errors.New("参数错误")
	}
	return s.addToCartOnce(ctx, buyerID, req.ProductID, req.SkuID, req.Quantity)
}

// addToCartOnce 单次加购:数量校验 → 商品上架校验 → 规格解析 → 累加上限校验 →
// Upsert(同买家同 SKU 累加,入库落解析后的真实 SKU ID,保证联合唯一键正确合并)。
func (s *BuyerService) addToCartOnce(ctx context.Context, buyerID, productID, skuID uint, qty decimal.Decimal) error {
	if !qty.IsPositive() {
		return errors.New("商品数量必须大于 0")
	}
	if qty.GreaterThan(decimal.NewFromInt(cartMaxQty)) {
		return errors.New("单件商品数量不能超过 999")
	}
	p, err := s.prodRepo.GetOne(ctx, &repository.QueryOptions{
		Where: map[string]any{"id": productID, "status": crmmodel.ProductStatusOn},
	})
	if err != nil {
		return repository.NotFoundOr(err, "商品已下架或不存在")
	}
	sku, err := s.skuRepo.ResolveForProduct(ctx, productID, skuID)
	if err != nil {
		return errors.New("商品「" + p.Name + "」" + err.Error())
	}
	// 同 SKU 累加后仍须 ≤999(尚无该项时忽略)
	existing, err := s.cartRepo.GetOne(ctx, &repository.QueryOptions{
		Where: map[string]any{"user_id": buyerID, "sku_id": sku.ID},
	})
	if err != nil && !repository.IsNotFound(err) {
		return err
	}
	if existing != nil && existing.Quantity.Add(qty).GreaterThan(decimal.NewFromInt(cartMaxQty)) {
		return errors.New("该商品购物车数量已达上限")
	}
	return s.cartRepo.Upsert(ctx, &mallmodel.MallCartItem{
		UserID:    buyerID,
		ProductID: productID,
		SkuID:     sku.ID,
		Quantity:  qty,
	})
}

// UpdateCartItem 修改购物车项数量。
func (s *BuyerService) UpdateCartItem(ctx context.Context, buyerID, id uint, quantity decimal.Decimal) error {
	if !quantity.IsPositive() {
		return errors.New("商品数量必须大于 0")
	}
	if quantity.GreaterThan(decimal.NewFromInt(cartMaxQty)) {
		return errors.New("单件商品数量不能超过 999")
	}
	item, err := s.cartRepo.GetForUser(ctx, id, buyerID)
	if err != nil {
		return err
	}
	item.Quantity = quantity
	return s.cartRepo.Update(ctx, item, "quantity")
}

// RemoveCartItem 移除单项(购物车是临时态,硬删不留软删)。
func (s *BuyerService) RemoveCartItem(ctx context.Context, buyerID, id uint) error {
	item, err := s.cartRepo.GetForUser(ctx, id, buyerID)
	if err != nil {
		return err
	}
	return repository.DBFrom(ctx).Unscoped().Delete(&mallmodel.MallCartItem{}, item.ID).Error
}

// ClearCart 清空买家购物车。
func (s *BuyerService) ClearCart(ctx context.Context, buyerID uint) error {
	return s.cartRepo.Clear(ctx, buyerID)
}

// MergeCart 合并(匿名)购物车:逐项校验加购,失败项跳过不阻断;返回合并后全量。
func (s *BuyerService) MergeCart(ctx context.Context, buyerID uint, items []CartMergeItem) ([]CartItemDTO, error) {
	for _, it := range items {
		// 失败项跳过(商品下架/规格失效/超限等),不阻断整批迁移
		_ = s.addToCartOnce(ctx, buyerID, it.ProductID, it.SkuID, it.Quantity)
	}
	return s.GetCart(ctx, buyerID)
}
