//go:build ccbox_payment_sandbox

package main

import (
	"context"

	"github.com/sylvinus/agent-vm/internal/supply"
)

// This read-only catalog is wired exclusively into the loopback sandbox.
type demoSupplier struct{}

const demoCode = "DEMO-SERVICE"

func (demoSupplier) Connect(context.Context) (supply.Shop, error) {
	return supply.Shop{Name: "离线模拟供货", Balance: "0"}, nil
}

func (demoSupplier) Items(context.Context) ([]supply.Group, error) {
	return []supply.Group{{Name: "测试服务", Children: []supply.Item{{Name: "模拟数字服务", Code: demoCode}}}}, nil
}

func (demoSupplier) Detail(_ context.Context, code string) (supply.Detail, error) {
	if code != demoCode {
		return supply.Detail{}, supply.ErrUnavailable
	}
	return supply.Detail{Item: supply.Item{Name: "模拟数字服务", Code: code}}, nil
}

func (demoSupplier) Quote(_ context.Context, spec supply.Spec) (supply.Quote, error) {
	if spec.Code != demoCode || spec.Race != "" || len(spec.SKU) != 0 {
		return supply.Quote{}, supply.ErrUnavailable
	}
	return supply.Quote{Stock: 10, Cost: 1200}, nil
}
