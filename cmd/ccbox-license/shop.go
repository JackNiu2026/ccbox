package main

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/sylvinus/agent-vm/internal/license"
)

func (a *adminServer) products(r *http.Request, _ string) (any, error) {
	if r.Method == http.MethodGet {
		items, err := a.store.Products()
		return map[string]any{"products": items}, err
	}
	var in struct {
		ID       string `json:"id"`
		Price    int    `json:"price_fen"`
		Enabled  *bool  `json:"enabled"`
		Revision int    `json:"revision"`
	}
	if err := decodeBody(r, &in); err != nil {
		return nil, err
	}
	if in.Enabled == nil {
		return nil, badRequest("请选择上架状态")
	}
	before, after, err := a.store.UpdateProduct(in.ID, in.Revision, in.Price, *in.Enabled)
	if errors.Is(err, license.ErrShopChanged) {
		return nil, apiError{http.StatusConflict, err.Error()}
	}
	if errors.Is(err, license.ErrShopPrice) {
		return nil, badRequest(err.Error())
	}
	if err != nil {
		return nil, err
	}
	a.audit.record(a.now(), "products.update", fmt.Sprintf("%s · %d → %d 分 · 上架 %t → %t", after.ID, before.Price, after.Price, before.Enabled, after.Enabled), clientAddress(r))
	return after, nil
}

func (a *accountAPI) catalog(r *http.Request, _ accountRequest, _ string) (any, error) {
	if !a.limiter.allow("catalog:"+clientAddress(r), 240, time.Minute, a.now()) {
		return nil, tooMany()
	}
	items, err := a.store.Products()
	if err != nil {
		return nil, err
	}
	return map[string]any{"products": slices.DeleteFunc(items, func(p license.Product) bool { return !p.Enabled })}, nil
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
	items, err := a.store.ShopOrders(account.ID, in.Action, in.Target, revision, now)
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
