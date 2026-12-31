package license

import (
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sylvinus/agent-vm/internal/host"
)

var errCommerceMode = errors.New("订单或授权数据与当前运行模式不符，请核对正式目录与测试目录")

func (s *Store) SetStorefront(recommended string, paused bool) error {
	return s.withCatalog(func(dir string, c *Catalog) error {
		if !slices.ContainsFunc(c.Products, func(p Product) bool { return p.ID == recommended && licenseSKU(p) }) {
			return ErrShopData
		}
		c.Recommended, c.Paused = recommended, paused
		return writeLedger(dir, filepath.Join(dir, "catalog.json"), c)
	})
}

// OpenCommerce runs before serving requests. Only the server links the driver.
// Migrate legacy order snapshots once without modifying the source files.
func (s *Store) OpenCommerce() error {
	return s.withCatalog(func(dir string, _ *Catalog) error {
		path := filepath.Join(dir, "orders.sqlite")
		f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
		if err != nil {
			return err
		}
		if err = f.Close(); err != nil {
			return err
		}
		if err = host.ProtectFile(path); err != nil {
			return err
		}
		db, err := sql.Open("sqlite", path)
		if err != nil {
			return err
		}
		db.SetMaxOpenConns(1)
		defer func() {
			if s.commerce != db {
				db.Close()
			}
		}()
		if _, err = db.Exec("PRAGMA busy_timeout=5000; PRAGMA synchronous=FULL;"); err != nil {
			return err
		}
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		_, err = tx.Exec(`
 CREATE TABLE IF NOT EXISTS orders(
 id TEXT PRIMARY KEY,account TEXT NOT NULL,sku TEXT NOT NULL,created INTEGER NOT NULL,expires INTEGER NOT NULL,
 status TEXT NOT NULL, name TEXT NOT NULL, snapshot TEXT NOT NULL,txn TEXT UNIQUE, amount INTEGER NOT NULL,refund INTEGER NOT NULL DEFAULT 0, cost INTEGER NOT NULL DEFAULT 0);
 CREATE INDEX IF NOT EXISTS buyer_orders ON orders(account,created DESC);
 CREATE INDEX IF NOT EXISTS status_orders ON orders(status,created DESC);
 CREATE INDEX IF NOT EXISTS order_expiry ON orders(status,expires);
 CREATE UNIQUE INDEX IF NOT EXISTS pending_sku ON orders(account,sku) WHERE status='pending';
 CREATE TABLE IF NOT EXISTS events(seq INTEGER PRIMARY KEY,order_id TEXT NOT NULL,kind TEXT NOT NULL,ts INTEGER NOT NULL,UNIQUE(order_id,kind));
 CREATE TABLE IF NOT EXISTS native_attempts(
 order_id TEXT PRIMARY KEY REFERENCES orders(id),merchant TEXT NOT NULL,app TEXT NOT NULL,
 qr TEXT NOT NULL DEFAULT '',busy_until INTEGER NOT NULL DEFAULT 0,next_check INTEGER NOT NULL,
 checks INTEGER NOT NULL DEFAULT 0,closed INTEGER NOT NULL DEFAULT 0,
 event_id TEXT UNIQUE,review_detail TEXT);
 CREATE INDEX IF NOT EXISTS native_due ON native_attempts(next_check) WHERE closed=0;
 -- Older workers closed timed-out inquiries. Recover only these, never a hard mismatch.
 UPDATE native_attempts SET closed=0,review_detail='query_unresolved',next_check=0
 WHERE closed=1 AND order_id IN (SELECT id FROM orders WHERE status='exception' AND txn IS NULL)
 AND EXISTS(SELECT 1 FROM events e WHERE e.order_id=native_attempts.order_id AND e.kind='query_unresolved')
 AND NOT EXISTS(SELECT 1 FROM events e WHERE e.order_id=native_attempts.order_id AND e.kind IN ('identity_mismatch','settlement_mismatch','manual_review','captured'));
 UPDATE orders SET status='checking' WHERE status='exception' AND EXISTS(SELECT 1 FROM native_attempts WHERE order_id=orders.id AND closed=0 AND review_detail='query_unresolved');
 UPDATE orders SET status='checking' WHERE status='expired' AND EXISTS(SELECT 1 FROM native_attempts WHERE order_id=orders.id AND closed=0);
 CREATE TABLE IF NOT EXISTS native_audits(
 order_id TEXT PRIMARY KEY REFERENCES orders(id), due INTEGER NOT NULL,
 issue TEXT NOT NULL DEFAULT '',checked INTEGER NOT NULL DEFAULT 0,
 refund_no TEXT UNIQUE,refund_id TEXT UNIQUE);
 CREATE INDEX IF NOT EXISTS native_audit_due ON native_audits(due);
 INSERT OR IGNORE INTO native_audits(order_id,due) SELECT id,0 FROM orders JOIN native_attempts ON id=order_id WHERE status='paid';
 CREATE TABLE IF NOT EXISTS meta(key TEXT PRIMARY KEY);
 `)
		if err != nil {
			return err
		}
		// Existing attempts predate page pay and are exclusively WeChat.
		var hasChannel bool
		if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM pragma_table_info('native_attempts') WHERE name='channel')").Scan(&hasChannel); err != nil {
			return err
		}
		if !hasChannel {
			if _, err = tx.Exec("ALTER TABLE native_attempts ADD COLUMN channel TEXT NOT NULL DEFAULT 'wechat'"); err != nil {
				return err
			}
		}
		// The gateway operation is part of an attempt even before a response
		// arrives. Restarting or changing the configured mode cannot change it.
		var hasPrecreate bool
		if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM pragma_table_info('native_attempts') WHERE name='precreate')").Scan(&hasPrecreate); err != nil {
			return err
		}
		if !hasPrecreate {
			if _, err = tx.Exec("ALTER TABLE native_attempts ADD COLUMN precreate INTEGER NOT NULL DEFAULT 0"); err != nil {
				return err
			}
		}
		// Fresh sandboxes always get a separate directory. Reject a copied
		// test database, including old mock receipts without a mode marker.
		if s.sandbox {
			if _, err = tx.Exec("INSERT OR IGNORE INTO meta(key) VALUES('payment_sandbox')"); err != nil {
				return err
			}
		} else {
			var testData bool
			if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM meta WHERE key='payment_sandbox') OR EXISTS(SELECT 1 FROM orders WHERE txn GLOB 'mock_*')").Scan(&testData); err != nil {
				return err
			}
			if testData {
				return errCommerceMode
			}
		}
		var done int
		if err = tx.QueryRow("SELECT count(*) FROM meta WHERE key='import_v1'").Scan(&done); err != nil {
			return err
		}
		if done == 0 {
			entries, err := os.ReadDir(dir)
			if err != nil {
				return err
			}
			for _, entry := range entries {
				id, ok := strings.CutSuffix(entry.Name(), ".json")
				if !ok || len(id) != 32 || !entry.Type().IsRegular() {
					continue
				}
				if _, err = hex.DecodeString(id); err != nil {
					continue
				}
				orders, err := readOrders(filepath.Join(dir, entry.Name()), time.Now())
				if err != nil {
					return err
				}
				for _, o := range orders {
					if o.ID == "" || o.Payment != nil || !slices.Contains([]string{"pending", "cancelled", "expired"}, o.Status) {
						return ErrShopData
					}
					if err = addOrder(tx, id, o, 0); err != nil {
						return err
					}
				}
			}
			if _, err = tx.Exec("INSERT INTO meta VALUES('import_v1')"); err != nil {
				return err
			}
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		s.commerce = db
		return nil
	})
}
func (s *Store) CloseCommerce() {
	if s.commerce != nil {
		s.commerce.Close()
		s.commerce = nil
	}
}

func addOrder(tx *sql.Tx, account string, o Order, cost int) error {
	data, err := json.Marshal(o)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT INTO orders(id,account,sku,created,expires,status,name,snapshot,amount,cost) VALUES(?,?,?,?,?,?,?,?,?,?)", o.ID, account, o.Product.ID, o.Created, o.Expires, o.Status, o.Product.Name, string(data), o.Product.Price, cost)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT INTO events(order_id,kind,ts) VALUES(?,?,?)", o.ID, "created", o.Created)
	return err
}

// All state transitions and their audit event commit together. The caller
// holds the cross-process shop lock. No network work runs under this lock.
func (s *Store) transition(o Order, event string, now time.Time) error {
	data, err := json.Marshal(o)
	if err != nil {
		return err
	}
	var txn any
	refund := 0
	if o.Payment != nil {
		txn = o.Payment.ID
		if o.Payment.RefundedAt != 0 {
			refund = o.Payment.RefundFen
		}
	}
	tx, err := s.commerce.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, err := tx.Exec("UPDATE orders SET status=?,snapshot=?,txn=?,refund=? WHERE id=?", o.Status, string(data), txn, refund, o.ID)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return ErrNotFound
	}
	_, err = tx.Exec("INSERT INTO events(order_id,kind,ts) VALUES(?,?,?)", o.ID, event, now.Unix())
	if err != nil {
		return err
	}
	if event == "refunded" && !s.sandbox {
		if _, err = tx.Exec("UPDATE native_audits SET issue='',checked=? WHERE order_id=?", now.Unix(), o.ID); err != nil {
			return err
		}
	}
	if event == "delivered" && !s.sandbox {
		if _, err = tx.Exec("INSERT INTO native_audits(order_id,due) VALUES(?,?)", o.ID, now.Unix()+86400); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) order(account, id string) (Order, error) {
	var data, status string
	var o Order
	err := s.commerce.QueryRow("SELECT snapshot,status FROM orders WHERE account=? AND id=?", account, id).Scan(&data, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return o, ErrNotFound
	}
	if err != nil {
		return o, err
	}
	err = json.Unmarshal([]byte(data), &o)
	o.Status = status
	return o, err
}

func (s *Store) queryOrders(where string, args []any, offset int) ([]AdminOrder, error) {
	rows, err := s.commerce.Query("SELECT account,snapshot,status,coalesce((SELECT issue FROM native_audits WHERE order_id=orders.id),(SELECT review_detail FROM native_attempts WHERE order_id=orders.id AND closed=0),'') FROM orders WHERE "+where+" ORDER BY created DESC,rowid DESC LIMIT 50 OFFSET ?", append(args, offset)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AdminOrder{}
	for rows.Next() {
		var account, data, status, issue string
		if err = rows.Scan(&account, &data, &status, &issue); err != nil {
			return nil, err
		}
		var o Order
		if err = json.Unmarshal([]byte(data), &o); err != nil {
			return nil, err
		}
		o.Status = status
		o.ReconcileIssue = issue
		out = append(out, AdminOrder{o, account})
	}
	return out, rows.Err()
}

// ErrOrderAccepted distinguishes committed mutations from failed reads of
// their updated order history. Clients should list, never repeat the mutation.
var ErrOrderAccepted = errors.New("订单操作已受理，请刷新原订单确认结果，勿重复提交")

func (s *Store) databaseOrders(account, action, target string, revision int, now time.Time) ([]Order, error) {
	out := []Order{}
	accepted := false
	err := s.withCatalog(func(_ string, c *Catalog) error {
		if err := s.resumeLocked(now); err != nil {
			return err
		}
		switch action {
		case "list":
		case "create":
			if (!s.sandbox && !s.PaymentsEnabled()) || c.Paused {
				return ErrPaymentUnavailable
			}
			i := slices.IndexFunc(c.Products, func(p Product) bool { return p.ID == target && p.Revision == revision && c.Listed(p) })
			if i < 0 {
				return ErrShopChanged
			}
			p := c.Products[i]
			if !s.sandbox && !licenseSKU(p) {
				return ErrPaymentUnavailable
			}
			var unresolved bool
			if err := s.commerce.QueryRow("SELECT EXISTS(SELECT 1 FROM orders JOIN native_attempts ON orders.id=order_id WHERE account=? AND sku=? AND status<>'pending' AND closed=0)", account, p.ID).Scan(&unresolved); err != nil {
				return err
			}
			if unresolved {
				return ErrNativeBusy
			}
			var prior string
			err := s.commerce.QueryRow("SELECT snapshot FROM orders WHERE account=? AND sku=? AND status='pending'", account, p.ID).Scan(&prior)
			if err == nil {
				var old Order
				if json.Unmarshal([]byte(prior), &old) != nil || old.Product != p {
					return ErrShopChanged
				}
			} else if errors.Is(err, sql.ErrNoRows) {
				id, err := randomHex(12)
				if err != nil {
					return err
				}
				tx, err := s.commerce.Begin()
				if err != nil {
					return err
				}
				defer tx.Rollback()
				o := Order{ID: id, Product: p, Created: now.Unix(), Expires: now.Add(OrderLifetime).Unix(), Status: "pending", Fulfillment: "waiting"}
				if err = addOrder(tx, account, o, c.Bindings[p.ID].Ceiling); err != nil {
					return err
				}
				if err = tx.Commit(); err != nil {
					return err
				}
			} else {
				return err
			}
		case "cancel":
			o, err := s.order(account, target)
			if err != nil {
				return err
			}
			var started bool
			if err = s.commerce.QueryRow("SELECT EXISTS(SELECT 1 FROM native_attempts WHERE order_id=?)", o.ID).Scan(&started); err != nil {
				return err
			}
			if started {
				return ErrShopRequest
			}
			if o.Status != "cancelled" {
				if o.Status != "pending" || o.Expires <= now.Unix() {
					return ErrShopRequest
				}
				o.Status = "cancelled"
				if err = s.transition(o, "cancelled", now); err != nil {
					return err
				}
			}
		default:
			return ErrShopRequest
		}
		accepted = action != "list"
		rows, err := s.commerce.Query("SELECT snapshot,status,coalesce((SELECT channel FROM native_attempts WHERE order_id=orders.id AND closed=0),'') FROM orders WHERE account=? AND (status IN ('checking','pending','review','processing','refunding') OR id IN (SELECT id FROM orders WHERE account=? ORDER BY created DESC,rowid DESC LIMIT 50)) ORDER BY created DESC,rowid DESC", account, account)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var data, status string
			var o Order
			if err = rows.Scan(&data, &status, &o.PayChannel); err != nil {
				return err
			}
			if err = json.Unmarshal([]byte(data), &o); err != nil {
				return err
			}
			o.Status = status
			o.NativeStarted = o.PayChannel != ""
			out = append(out, o)
		}
		return rows.Err()
	})
	if err != nil && accepted {
		return nil, errors.Join(ErrOrderAccepted, err)
	}
	return out, err
}

func (s *Store) databaseAdminOrders(query, status string, offset int, now time.Time) ([]AdminOrder, int, error) {
	var rows []AdminOrder
	var total int
	err := s.withCatalog(func(_ string, _ *Catalog) error {
		if err := s.resumeLocked(now); err != nil {
			return err
		}
		where := "1=1"
		var args []any
		if status != "" {
			if status == "unmatched" {
				where += " AND (id IN (SELECT order_id FROM native_audits WHERE issue<>'') OR status IN ('checking','processing','refunding','exception'))"
			} else if status == "discrepancy" {
				where += " AND id IN (SELECT order_id FROM native_audits WHERE issue<>'')"
			} else {
				where += " AND status=?"
				args = append(args, status)
			}
		}
		if query != "" {
			where += " AND (instr(id,?) OR instr(account,?) OR instr(name,?) OR instr(txn,?))"
			args = append(args, query, query, query, query)
		}
		if err := s.commerce.QueryRow("SELECT count(*) FROM orders WHERE "+where, args...).Scan(&total); err != nil {
			return err
		}
		var err error
		rows, err = s.queryOrders(where, args, max(0, offset))
		return err
	})
	return rows, total, err
}

type CommerceReport struct {
	Orders    int   `json:"orders"`
	Paid      int   `json:"paid"`
	Sales     int64 `json:"sales_fen"`
	Refunds   int64 `json:"refund_fen"`
	Review    int   `json:"review"`
	CostLimit int64 `json:"cost_limit_fen"`
	Unmatched int   `json:"unmatched"`
}

func (s *Store) CommerceStats(now time.Time) (CommerceReport, error) {
	var r CommerceReport
	if s.commerce == nil {
		return r, nil
	}
	err := s.commerce.QueryRow(`SELECT count(*),count(txn),coalesce(sum(CASE WHEN txn IS NOT NULL THEN amount END),0),coalesce(sum(refund),0),count(*) FILTER(WHERE status='review'),coalesce(sum(CASE WHEN txn IS NOT NULL THEN cost END),0),count(*) FILTER(WHERE id IN (SELECT order_id FROM native_audits WHERE issue<>'') OR status IN ('checking','processing','refunding','exception')) FROM orders`).Scan(&r.Orders, &r.Paid, &r.Sales, &r.Refunds, &r.Review, &r.CostLimit, &r.Unmatched)
	return r, err
}
