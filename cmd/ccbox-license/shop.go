package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sylvinus/agent-vm/internal/license"
	"github.com/sylvinus/agent-vm/internal/supply"
)

// Only read methods can be reached from the store or administrator routes.
type supplierAPI interface {
	Connect(context.Context) (supply.Shop, error)
	Items(context.Context) ([]supply.Group, error)
	Detail(context.Context, string) (supply.Detail, error)
	Quote(context.Context, supply.Spec) (supply.Quote, error)
}

func catalogError(err error) error {
	switch {
	case errors.Is(err, license.ErrShopChanged):
		return apiError{http.StatusConflict, err.Error()}
	case errors.Is(err, license.ErrShopData), errors.Is(err, license.ErrShopPrice):
		return badRequest(err.Error())
	default:
		return err
	}
}

func (a *adminServer) categories(r *http.Request, _ string) (any, error) {
	var k license.Category
	if err := decodeBody(r, &k); err != nil {
		return nil, err
	}
	updated, err := a.store.SaveCategory(k)
	if err != nil {
		return nil, catalogError(err)
	}
	a.audit.record(a.now(), "products.category", fmt.Sprintf("%s · %s · 启用 %t", updated.ID, updated.Name, updated.Enabled), clientAddress(r))
	return updated, nil
}

func (a *adminServer) storeOrders(r *http.Request, _ string) (any, error) {
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	rows, total, err := a.store.AdminOrders(strings.TrimSpace(q.Get("q")), q.Get("status"), offset, a.now())
	return map[string]any{"orders": rows, "total": total}, err
}

func (a *adminServer) supplyLookup(r *http.Request, _ string) (any, error) {
	var in struct {
		Action string
		Spec   supply.Spec
	}
	if err := decodeBody(r, &in); err != nil {
		return nil, err
	}
	if a.supplier == nil {
		return nil, badRequest("请先在服务器配置供货商户和密钥文件")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 7*time.Second)
	defer cancel()
	var result any
	var err error
	switch in.Action {
	case "connect":
		result, err = a.supplier.Connect(ctx)
	case "items":
		result, err = a.supplier.Items(ctx)
	case "detail":
		result, err = a.supplier.Detail(ctx, in.Spec.Code)
	case "quote":
		result, err = a.supplier.Quote(ctx, in.Spec)
	default:
		return nil, badRequest("不支持此供货操作")
	}
	if err != nil {
		return nil, badRequest(err.Error())
	}
	return result, nil
}

// Only fixed variants without custom buyer fields are publishable. Recheck
// this at checkout because a merchant can change its required inputs.
func available(ctx context.Context, client supplierAPI, b license.Binding) error {
	if client == nil || !b.Spec.Valid() {
		return supply.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	d, err := client.Detail(ctx, b.Spec.Code)
	if err != nil {
		return err
	}
	switch strings.TrimSpace(string(d.Widget)) {
	case "", "null", "[]", "{}", `""`:
	default:
		return errors.New("此商品要求额外资料，暂不支持自动下单")
	}
	q, err := client.Quote(ctx, b.Spec)
	if err != nil {
		return err
	}
	if q.Stock <= 0 {
		return errors.New("当前规格暂无库存")
	}
	if q.Cost > b.Ceiling {
		return errors.New("最新采购价超出限价")
	}
	return nil
}

func (a *adminServer) products(r *http.Request, _ string) (any, error) {
	if r.Method == "GET" {
		c, err := a.store.Catalog()
		return map[string]any{"products": c.Products, "categories": c.Categories, "bindings": c.Bindings, "configured": a.supplier != nil}, err
	}
	var in struct {
		license.Product
		Binding *license.Binding `json:"binding"`
		Enabled *bool            `json:"enabled"`
	}
	if err := decodeBody(r, &in); err != nil {
		return nil, err
	}
	if in.Enabled == nil {
		return nil, badRequest("请选择上架状态")
	}
	in.Product.Enabled = *in.Enabled
	if in.Kind == license.PartnerProduct && in.Product.Enabled {
		if in.Binding == nil {
			return nil, badRequest("缺少供货规格")
		}
		if err := available(r.Context(), a.supplier, *in.Binding); err != nil {
			return nil, badRequest(err.Error())
		}
	}
	before, after, err := a.store.SaveProduct(in.Product, in.Binding)
	if err != nil {
		return nil, catalogError(err)
	}
	a.audit.record(a.now(), "products.update", fmt.Sprintf("%s · %d → %d 分 · 上架 %t → %t", after.ID, before.Price, after.Price, before.Enabled, after.Enabled), clientAddress(r))
	return after, nil
}

func (a *accountAPI) catalog(r *http.Request, _ accountRequest, _ string) (any, error) {
	if !a.limiter.allow("catalog:"+clientAddress(r), 240, time.Minute, a.now()) {
		return nil, tooMany()
	}
	c, err := a.store.Catalog()
	if err != nil {
		return nil, err
	}
	items := slices.DeleteFunc(c.Products, func(p license.Product) bool {
		return !c.Listed(p) || p.Kind == license.PartnerProduct && a.supplier == nil
	})
	groups := slices.DeleteFunc(c.Categories, func(k license.Category) bool { return !k.Enabled })
	return map[string]any{"products": items, "categories": groups}, nil
}

func (a *accountAPI) orders(r *http.Request, in accountRequest, token string) (any, error) {
	now := a.now()
	if !a.limiter.allow("orders:"+clientAddress(r), 90, time.Minute, now) {
		return nil, tooMany()
	}
	account, err := a.store.Account(token, in.Device, now)
	if err != nil {
		return nil, err
	}
	if account.Username != in.Username {
		return nil, reject(http.StatusConflict, "account_changed", "当前账户已切换，请刷新后重试")
	}
	revision, _ := strconv.Atoi(in.Revision)
	if in.Action == "create" {
		c, err := a.store.Catalog()
		if err != nil {
			return nil, err
		}
		idx := slices.IndexFunc(c.Products, func(p license.Product) bool { return p.ID == in.Target && p.Revision == revision && c.Listed(p) })
		if idx < 0 {
			return nil, reject(409, "product_changed", license.ErrShopChanged.Error())
		}
		if c.Products[idx].Kind == license.PartnerProduct {
			if !a.limiter.allow("quote:"+account.ID, 12, time.Minute, now) {
				return nil, tooMany()
			}
			if err = available(r.Context(), a.supplier, c.Bindings[in.Target]); err != nil {
				return nil, reject(422, "unavailable", "该规格暂不可售，请稍后重试或联系商家")
			}
		}
	}
	items, err := a.store.ShopOrders(account.ID, in.Action, in.Target, revision, a.now())
	switch {
	case errors.Is(err, license.ErrShopChanged):
		return nil, reject(http.StatusConflict, "product_changed", err.Error())
	case errors.Is(err, license.ErrShopRequest):
		return nil, reject(http.StatusBadRequest, "invalid_order", err.Error())
	case errors.Is(err, license.ErrPaymentUnavailable):
		return nil, reject(http.StatusNotImplemented, "payment_unavailable", err.Error())
	case err != nil:
		return nil, err
	}
	return map[string]any{"orders": items, "account_expires": account.Expires}, nil
}
