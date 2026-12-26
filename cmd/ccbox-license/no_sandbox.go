//go:build !ccbox_payment_sandbox

package main

import "errors"

func runPaymentSandbox(string) error {
	return errors.New("payment sandbox unavailable in production builds")
}
