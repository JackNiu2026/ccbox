package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sylvinus/agent-vm/internal/host"
	"github.com/sylvinus/agent-vm/internal/license"
)

var businessZone = time.FixedZone("CST", 8*3600)
var orderNumber = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{2,63}$`)
var appVersion = regexp.MustCompile(`^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}$`)

type sale struct {
	ID       string `json:"id"`
	Channel  string `json:"channel"`
	Account  string `json:"account,omitempty"`
	Code     string `json:"code,omitempty"`
	Kind     string `json:"kind"`
	Days     int    `json:"days"`
	Fee      int64  `json:"fee"`
	Paid     int64  `json:"paid"`
	Refund   int64  `json:"refund,omitempty"`
	Returned int64  `json:"returned,omitempty"`
	Operator string `json:"operator"`
}
type followUp struct {
	Expires int64  `json:"expires"`
	At      int64  `json:"at"`
	Actor   string `json:"actor"`
}
type businessBook struct {
	Channels  map[string]bool     `json:"channels"`
	Sales     []sale              `json:"sales"`
	Follow    map[string]followUp `json:"follow"`
	Versions  map[string]string   `json:"versions"`
	Threshold int                 `json:"threshold"`
}

func (a *adminServer) registerBusiness(mux *http.ServeMux) {
	for _, name := range []string{"sales", "channels", "reminders", "versions"} {
		mux.HandleFunc("POST "+adminPrefix+"api/"+name, a.api(true, a.recordBusiness))
	}
	for _, name := range []string{"business", "sales", "reminders", "search"} {
		mux.HandleFunc("GET "+adminPrefix+"api/"+name, a.api(true, a.businessReport))
	}
}
func (a *adminServer) bookPath() string { return filepath.Join(a.audit.dir, "admin-sales.json") }
func (a *adminServer) loadBook() (businessBook, error) {
	b := businessBook{Channels: map[string]bool{"QQ": true, "淘宝": true, "官网": true, "代理": true}, Sales: []sale{}, Follow: map[string]followUp{}, Versions: map[string]string{}, Threshold: 10}
	data, err := os.ReadFile(a.bookPath())
	if errors.Is(err, os.ErrNotExist) {
		return b, nil
	}
	if err != nil {
		return b, err
	}
	b.Channels = nil
	if err = json.Unmarshal(data, &b); err != nil {
		return b, err
	}
	if b.Channels == nil || b.Follow == nil || b.Versions == nil {
		return b, errors.New("incomplete sales book")
	}
	return b, nil
}
func (a *adminServer) saveBook(b businessBook) error {
	if err := host.EnsurePrivateDir(a.audit.dir); err != nil {
		return err
	}
	f, err := os.CreateTemp(a.audit.dir, ".admin-sales-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = host.ProtectFile(f.Name()); err == nil {
		err = json.NewEncoder(f).Encode(b)
	}
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), a.bookPath())
}

func contains(value, query string) bool {
	return strings.Contains(strings.ToLower(value), strings.ToLower(strings.TrimSpace(query)))
}
func (a *adminServer) recordBusiness(r *http.Request, _ string) (any, error) {
	var in struct {
		ID        string
		Channel   string
		Enabled   *bool
		Account   string
		Code      string
		Days      int
		Fee       int64
		Kind      string
		Paid      int64
		Refund    int64
		Expires   int64
		Version   string
		Threshold *int
	}
	if err := decodeBody(r, &in); err != nil {
		return nil, err
	}
	now := a.now()
	action := strings.TrimPrefix(r.URL.Path, adminPrefix+"api/")
	a.businessMu.Lock()
	defer a.businessMu.Unlock()
	b, err := a.loadBook()
	if err != nil {
		return nil, err
	}
	detail := ""
	switch action {
	case "channels":
		if in.Threshold != nil {
			if *in.Threshold < 0 || *in.Threshold > 100000 {
				return nil, badRequest("库存阈值应为 0 到 100000")
			}
			b.Threshold = *in.Threshold
			detail = fmt.Sprintf("库存预警 %d", b.Threshold)
		} else {
			if in.Enabled == nil || !validChannel.MatchString(in.Channel) || !hasChannel(b, in.Channel) && len(b.Channels) >= 50 {
				return nil, badRequest("渠道名限 1–20 个汉字、字母或数字，最多 50 个渠道")
			}
			b.Channels[in.Channel] = *in.Enabled
			detail = fmt.Sprintf("%s · 启用 %t", in.Channel, *in.Enabled)
		}
	case "reminders", "versions":
		u, err := a.store.User(in.Account, now)
		if err != nil {
			return nil, err
		}
		if action == "reminders" {
			if u.Status != license.UserActive || u.Expires != in.Expires || u.Expires > now.Add(7*24*time.Hour).Unix() {
				return nil, badRequest("到期信息已变化，请刷新")
			}
			b.Follow[u.ID] = followUp{u.Expires, now.Unix(), actor(r)}
		} else {
			if !appVersion.MatchString(in.Version) {
				return nil, badRequest("请填写客户确认的版本号")
			}
			b.Versions[u.ID] = in.Version
		}
		detail = u.ID + " " + in.Version
	case "sales":
		if !orderNumber.MatchString(in.ID) {
			return nil, badRequest("订单号限 3–64 位字母、数字、点、横线或下划线")
		}
		idx := slices.IndexFunc(b.Sales, func(o sale) bool { return strings.EqualFold(o.ID, in.ID) })
		if in.Kind == "refund" {
			if actor(r) != a.user {
				return nil, apiError{http.StatusForbidden, "仅主管理员可以登记退款"}
			}
			if idx < 0 || in.Refund < 1 || in.Refund > b.Sales[idx].Fee || b.Sales[idx].Returned != 0 {
				return nil, badRequest("请核对退款金额和订单状态，不可重复退款")
			}
			b.Sales[idx].Refund = in.Refund
			b.Sales[idx].Returned = now.Unix()
			action = "refund"
			detail = fmt.Sprintf("%s · %d 分", in.ID, in.Refund)
			break
		}
		if idx >= 0 {
			return nil, badRequest("该订单号已登记")
		}
		if !b.Channels[in.Channel] || in.Days != 7 && in.Days != 30 || in.Fee < 1 || in.Fee > 99999999 || in.Kind != "new" && in.Kind != "renew" || in.Paid <= 0 || in.Paid > now.Unix() {
			return nil, badRequest("请核对渠道、卡种、实付金额和付款时间")
		}
		if in.Code != "" {
			snapshot, err := a.store.Snapshot()
			if err != nil {
				return nil, err
			}
			i := slices.IndexFunc(snapshot.Codes, func(c license.CodeInfo) bool {
				return c.ID == in.Code && c.Kind == license.KindCode && c.Status != license.StatusRevoked && c.DurationDays == in.Days
			})
			if i < 0 || slices.ContainsFunc(b.Sales, func(o sale) bool { return o.Code == in.Code }) {
				return nil, badRequest("卡号标识无效、时长不符或已关联订单")
			}
			if id := snapshot.Codes[i].Account; id != "" {
				if in.Account != "" && id != in.Account {
					return nil, badRequest("兑换账户与订单不匹配")
				}
				in.Account = id
			}
		}
		if in.Account == "" && in.Code == "" {
			return nil, badRequest("请关联用户或激活码标识")
		}
		if in.Account != "" {
			if !validUserID(in.Account) {
				return nil, badRequest("账户编号无效")
			}
			if _, err = a.store.User(in.Account, now); err != nil {
				return nil, err
			}
		}
		b.Sales = append(b.Sales, sale{ID: in.ID, Channel: in.Channel, Account: in.Account, Code: in.Code, Days: in.Days, Kind: in.Kind, Fee: in.Fee, Paid: in.Paid, Operator: actor(r)})
		detail = fmt.Sprintf("%s · %s · %d 分", in.ID, in.Channel, in.Fee)
	default:
		return nil, badRequest("操作无效")
	}
	if err = a.saveBook(b); err != nil {
		return nil, err
	}
	a.audit.recordBy(actor(r), now, "business."+action, detail, clientAddress(r))
	return map[string]bool{"ok": true}, nil
}

var validChannel = regexp.MustCompile(`^[\p{Han}a-zA-Z0-9_-]{1,20}$`)

func hasChannel(b businessBook, k string) bool { _, ok := b.Channels[k]; return ok }
