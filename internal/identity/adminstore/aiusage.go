package adminstore

import (
	"context"
)

// AIUse is how often one account used one AI feature on one day. KeyID is the account's
// gateway credential, empty when it has none.
type AIUse struct {
	UserID  int64
	Email   string
	KeyID   string
	Day     string
	Feature string
	Used    int64
}

// AIUsage returns the metered AI actions of the last days days, today included.
func (s *Store) AIUsage(ctx context.Context, days int) ([]AIUse, error) {
	rows, err := s.pool.Query(ctx, `SELECT u.id, u.email, COALESCE(u.llm_key_id, ''),
			to_char(d.day, 'YYYY-MM-DD'), d.feature, d.used
		FROM usage_daily d JOIN users u ON u.id = d.user_id
		WHERE d.used > 0 AND d.day > current_date - $1::int
		ORDER BY d.day, u.id, d.feature`, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []AIUse{}
	for rows.Next() {
		var a AIUse
		if err := rows.Scan(&a.UserID, &a.Email, &a.KeyID, &a.Day, &a.Feature, &a.Used); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
