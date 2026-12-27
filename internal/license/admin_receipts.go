package license

import "encoding/json"

// AdminReceipt omits fulfillment data, purchasing terms, and provider payloads.
// The projection does not run payment reconciliation on dashboard reads.
type AdminReceipt struct {
	ID, Account, Status, Name string
	Created                   int64
	Days, Price               int
	Payment                   *Payment
}

func (s *Store) AdminReceipts(paidOnly bool) ([]AdminReceipt, error) {
	if s.commerce == nil {
		return nil, nil
	}
	query := "SELECT id,account,status,name,created,amount,snapshot FROM orders"
	if paidOnly {
		query += " WHERE txn IS NOT NULL"
	}
	rows, err := s.commerce.Query(query + " ORDER BY created DESC, id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AdminReceipt
	for rows.Next() {
		var item AdminReceipt
		var payload []byte
		if err := rows.Scan(&item.ID, &item.Account, &item.Status, &item.Name, &item.Created, &item.Price, &payload); err != nil {
			return nil, err
		}
		var snap struct {
			Product struct {
				Days int `json:"days"`
			} `json:"product"`
			Payment *Payment `json:"payment"`
		}
		if err := json.Unmarshal(payload, &snap); err != nil {
			return nil, err
		}
		item.Days, item.Payment = snap.Product.Days, snap.Payment
		out = append(out, item)
	}
	return out, rows.Err()
}
