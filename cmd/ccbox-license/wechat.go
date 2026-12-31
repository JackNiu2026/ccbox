package main

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/sylvinus/agent-vm/internal/host"
	"github.com/sylvinus/agent-vm/internal/license"
	"github.com/sylvinus/agent-vm/internal/payment"
	"github.com/wechatpay-apiv3/wechatpay-go/core"
	"github.com/wechatpay-apiv3/wechatpay-go/core/auth/validators"
	"github.com/wechatpay-apiv3/wechatpay-go/core/auth/verifiers"
	"github.com/wechatpay-apiv3/wechatpay-go/core/notify"
	"github.com/wechatpay-apiv3/wechatpay-go/core/option"
	"github.com/wechatpay-apiv3/wechatpay-go/services/payments"
	"github.com/wechatpay-apiv3/wechatpay-go/services/payments/native"
	"github.com/wechatpay-apiv3/wechatpay-go/services/refunddomestic"
	"github.com/wechatpay-apiv3/wechatpay-go/utils"
)

const nativeNotifyPath = "/v1/payments/wechat/notify"

var errWXConfig = errors.New("invalid CCBOX_WECHAT configuration: verify buyer scope, IDs, HTTPS callback, private file permissions and certificate pair")
var errWXResponse = errors.New("unverified WeChat Pay response")
var nativeOrderID = regexp.MustCompile("^[a-f0-9]{24}$")

type wxGateway struct {
	merchant, app, callback, buyer string
	api                            native.NativeApiService
	replies                        *validators.WechatPayResponseValidator
	handler                        *notify.Handler
}

var _ payment.Gateway = (*wxGateway)(nil)

func wxFromEnv() (*wxGateway, error) {
	env := func(field string) string { return os.Getenv("CCBOX_WECHAT_" + field) }
	switch env("ENABLED") {
	case "", "0":
		return nil, nil
	case "1":
	default:
		return nil, errWXConfig
	}
	return loadWXConfig()
}

func loadWXConfig() (*wxGateway, error) {
	env := func(field string) string { return os.Getenv("CCBOX_WECHAT_" + field) }
	buyer := env("BUYER")
	if buyer != "all" && buyer != "paused" && !regexp.MustCompile("^[a-f0-9]{32}$").MatchString(buyer) {
		return nil, errWXConfig
	}
	merchant, app, kid := env("MCHID"), env("APPID"), env("PUBLIC_KEY_ID")
	u, err := url.Parse(env("NOTIFY_URL"))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != nativeNotifyPath || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery ||
		!regexp.MustCompile("^[0-9]{8,15}$").MatchString(merchant) || !regexp.MustCompile("^wx[a-zA-Z0-9]{16}$").MatchString(app) || !regexp.MustCompile("^PUB_KEY_ID_[0-9]+$").MatchString(kid) {
		return nil, errWXConfig
	}
	for _, name := range []string{"PRIVATE_KEY_FILE", "API_V3_KEY_FILE"} {
		if host.CheckPrivateFile(env(name)) != nil {
			return nil, errWXConfig
		}
	}
	secret, err := os.ReadFile(env("API_V3_KEY_FILE"))
	if err != nil {
		return nil, errWXConfig
	}
	v3 := strings.TrimRight(string(secret), "\r\n")
	if !regexp.MustCompile("^[A-Za-z0-9]{32}$").MatchString(v3) {
		return nil, errWXConfig
	}
	priv, err := utils.LoadPrivateKeyWithPath(env("PRIVATE_KEY_FILE"))
	if err != nil || priv.N.BitLen() < 2048 {
		return nil, errWXConfig
	}
	cert, err := utils.LoadCertificateWithPath(env("CERT_FILE"))
	if err != nil || !priv.PublicKey.Equal(cert.PublicKey) || time.Now().Before(cert.NotBefore) || !time.Now().Before(cert.NotAfter) {
		return nil, errWXConfig
	}
	pub, err := utils.LoadPublicKeyWithPath(env("PUBLIC_KEY_FILE"))
	if err != nil || pub.N.BitLen() < 2048 || pub.Equal(&priv.PublicKey) {
		return nil, errWXConfig
	}
	g, err := newWXGateway(merchant, app, u.String(), utils.GetCertificateSerialNumber(*cert), kid, v3, priv, pub, http.DefaultTransport)
	if err != nil {
		return nil, err
	}
	g.buyer = buyer
	return g, nil
}

func newWXGateway(m, app, callback, serial, kid, v3 string, priv *rsa.PrivateKey, pub *rsa.PublicKey, transport http.RoundTripper) (*wxGateway, error) {
	client, err := core.NewClient(context.Background(),
		option.WithWechatPayPublicKeyAuthCipher(m, serial, priv, kid, pub),
		option.WithHTTPClient(&http.Client{Transport: transport, Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}))
	if err != nil {
		return nil, errWXConfig
	}
	verifier := verifiers.NewSHA256WithRSAPubkeyVerifier(kid, *pub)
	h, err := notify.NewRSANotifyHandler(v3, verifier)
	if err != nil {
		return nil, errWXConfig
	}
	return &wxGateway{merchant: m, app: app, callback: callback, api: native.NativeApiService{Client: client}, handler: h, replies: validators.NewWechatPayResponseValidator(verifier)}, nil
}

func (w *wxGateway) Identity() (string, string) { return w.merchant, w.app }
func (w *wxGateway) Create(ctx context.Context, i payment.Intent) (payment.Checkout, error) {
	if i.Channel != payment.WeChat || i.Merchant != w.merchant || !nativeOrderID.MatchString(i.Order) || i.Currency != "CNY" || i.AmountFen <= 0 || i.Expires <= time.Now().Unix() {
		return payment.Checkout{}, errWXResponse
	}
	expiry := time.Unix(i.Expires, 0).In(time.FixedZone("CST", 8*3600))
	resp, result, err := w.api.Prepay(ctx, native.PrepayRequest{Appid: &w.app, Mchid: &w.merchant, Description: &i.Description, OutTradeNo: &i.Order, NotifyUrl: &w.callback, TimeExpire: &expiry, Amount: &native.Amount{Total: core.Int64(int64(i.AmountFen)), Currency: &i.Currency}})
	if err != nil {
		logWXError("prepay", err)
		// The SDK returns non-2xx responses before its normal signature check.
		var api *core.APIError
		if errors.As(err, &api) && api.StatusCode == http.StatusForbidden && api.Code == "NO_AUTH" &&
			result != nil && result.Response != nil && w.replies.Validate(ctx, result.Response) == nil {
			return payment.Checkout{}, license.ErrWeChatUnavailable
		}
	}
	if err != nil || resp == nil || resp.CodeUrl == nil || !validWeChatQR(*resp.CodeUrl) {
		return payment.Checkout{}, errWXResponse
	}
	return payment.Checkout{QRCodeURL: *resp.CodeUrl}, nil
}

func validWeChatQR(code string) bool {
	if len(code) > 512 || strings.ContainsAny(code, " \\#\r\n\t") {
		return false
	}
	u, err := url.Parse(code)
	if err != nil || u.Scheme != "weixin" || u.Host != "wxpay" || u.User != nil || u.Path != "/bizpayurl" {
		return false
	}
	args, err := url.ParseQuery(u.RawQuery)
	return err == nil && len(args["pr"]) == 1 && strings.TrimSpace(args.Get("pr")) != ""
}

func (w *wxGateway) Query(ctx context.Context, id string) (payment.Settlement, error) {
	if !nativeOrderID.MatchString(id) {
		return payment.Settlement{}, errWXResponse
	}
	tx, _, err := w.api.QueryOrderByOutTradeNo(ctx, native.QueryOrderByOutTradeNoRequest{Mchid: &w.merchant, OutTradeNo: &id})
	if err != nil {
		logWXError("query", err)
	}
	if err != nil || tx == nil || tx.Mchid == nil || tx.Appid == nil || tx.OutTradeNo == nil || tx.TradeState == nil {
		return payment.Settlement{}, errWXResponse
	}
	result := payment.Settlement{Channel: payment.WeChat, Merchant: *tx.Mchid, AppID: *tx.Appid, Order: *tx.OutTradeNo, State: *tx.TradeState}
	if result.State == "CLOSED" && result.AppID == "" && ((tx.TransactionId != nil && *tx.TransactionId != "") || (tx.SuccessTime != nil && *tx.SuccessTime != "")) {
		return payment.Settlement{}, errWXResponse
	}
	if result.State == "SUCCESS" || result.State == "REFUND" {
		if tx.TradeType == nil || *tx.TradeType != "NATIVE" || tx.Amount == nil || tx.Amount.Total == nil || tx.Amount.Currency == nil || (result.State == "SUCCESS" && tx.SuccessTime == nil) || tx.TransactionId == nil || *tx.TransactionId == "" || strings.HasPrefix(*tx.TransactionId, "mock_") {
			return payment.Settlement{}, errWXResponse
		}
		if result.State == "SUCCESS" {
			paid, err := time.Parse(time.RFC3339, *tx.SuccessTime)
			if err != nil {
				return payment.Settlement{}, errWXResponse
			}
			result.PaidAt, result.Success = paid.Unix(), true
		}
		result.Transaction = *tx.TransactionId
		result.AmountFen, result.Currency = int(*tx.Amount.Total), *tx.Amount.Currency
	}
	return result, nil
}

func (w *wxGateway) Close(ctx context.Context, id string) error {
	if !nativeOrderID.MatchString(id) {
		return errWXResponse
	}
	_, err := w.api.CloseOrder(ctx, native.CloseOrderRequest{Mchid: &w.merchant, OutTradeNo: &id})
	if err != nil {
		logWXError("close", err)
		return errWXResponse
	}
	return nil
}

var safeWXField = regexp.MustCompile("^[A-Za-z0-9_-]{1,80}$")

func logWXError(op string, err error) {
	var api *core.APIError
	if !errors.As(err, &api) {
		log.Printf("wechat %s transport or verification failure", op)
		return
	}
	safe := func(v string) string {
		if safeWXField.MatchString(v) {
			return v
		}
		return "-"
	}
	log.Printf("wechat %s http=%d code=%s request_id=%s", op, api.StatusCode, safe(api.Code), safe(api.Header.Get("Request-ID")))
}

func (w *wxGateway) LookupRefund(ctx context.Context, number string) (payment.RefundReceipt, error) {
	service := refunddomestic.RefundsApiService{Client: w.api.Client}
	r, _, err := service.QueryByOutRefundNo(ctx, refunddomestic.QueryByOutRefundNoRequest{OutRefundNo: &number})
	if err != nil {
		logWXError("refund_query", err)
	}
	if err != nil || r == nil || r.OutTradeNo == nil || r.TransactionId == nil || r.RefundId == nil || r.OutRefundNo == nil || r.Status == nil || r.SuccessTime == nil || r.Amount == nil || r.Amount.Total == nil || r.Amount.Refund == nil || r.Amount.Currency == nil {
		return payment.RefundReceipt{}, errWXResponse
	}
	return payment.RefundReceipt{Order: *r.OutTradeNo, Transaction: *r.TransactionId, Number: *r.OutRefundNo, ID: *r.RefundId, Status: string(*r.Status), Completed: r.SuccessTime.Unix(), Total: *r.Amount.Total, Amount: *r.Amount.Refund, Currency: *r.Amount.Currency}, nil
}

func (w *wxGateway) VerifyNotification(headers http.Header, raw []byte) (string, string, error) {
	var envelope notify.Request
	if json.Unmarshal(raw, &envelope) != nil || envelope.Resource == nil || len(envelope.Resource.Nonce) != 12 || envelope.Resource.OriginalType != "transaction" || envelope.Resource.Algorithm != "AEAD_AES_256_GCM" {
		return "", "", errWXResponse
	}
	req, err := http.NewRequest(http.MethodPost, w.callback, bytes.NewReader(raw))
	if err != nil {
		return "", "", errWXResponse
	}
	req.Header = headers.Clone()
	var tx payments.Transaction
	event, err := w.handler.ParseNotifyRequest(req.Context(), req, &tx)
	if err != nil || event.ID == "" || event.EventType != "TRANSACTION.SUCCESS" || event.ResourceType != "encrypt-resource" ||
		tx.Mchid == nil || *tx.Mchid != w.merchant || tx.Appid == nil || *tx.Appid != w.app || tx.TradeType == nil || *tx.TradeType != "NATIVE" || tx.TradeState == nil || *tx.TradeState != "SUCCESS" || tx.OutTradeNo == nil || !nativeOrderID.MatchString(*tx.OutTradeNo) {
		return "", "", errWXResponse
	}
	return *tx.OutTradeNo, event.ID, nil
}

func serveNative(mux *http.ServeMux, s *license.Store, g payment.Gateway) (func(), error) {
	return servePayments(mux, s, g, payment.WeChat, nativeNotifyPath)
}
func servePayments(mux *http.ServeMux, s *license.Store, g payment.Gateway, channel, path string) (func(), error) {
	if err := s.EnableProvider(channel, g); err != nil {
		return nil, err
	}
	lane := s.Provider(channel)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	wake := make(chan struct{}, 1)
	mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		id, event, err := g.VerifyNotification(r.Header, raw)
		if err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if err = lane.NotifyNative(id, event, time.Now()); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		select {
		case wake <- struct{}{}:
		default:
		}
		if channel == payment.Alipay {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = io.WriteString(w, "success")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	go func() {
		defer close(done)
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			case <-wake:
			}
			if err := lane.ReconcileNative(ctx, time.Now()); err != nil && ctx.Err() == nil {
				log.Print(channel, " 支付查单延后，已安排重试，请检查商户配置和订单状态")
			}
		}
	}()
	audited := make(chan struct{})
	go func() {
		defer close(audited)
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				if err := lane.AuditNative(ctx, now); err != nil && ctx.Err() == nil {
					log.Print(channel, " 已支付订单对账发现异常，请在订单管理核对")
				}
			}
		}
	}()
	return func() { cancel(); <-done; <-audited }, nil
}
