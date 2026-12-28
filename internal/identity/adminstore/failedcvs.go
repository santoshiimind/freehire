package adminstore

import "context"

// FailedResumeUsers returns up to limit accounts whose stored CV could not be read, newest
// upload first, and how many such accounts there are in all.
func (s *Store) FailedResumeUsers(ctx context.Context, limit int) (ids []int64, total int, err error) {
	rows, err := s.pool.Query(ctx, `SELECT id, count(*) OVER () FROM users
		WHERE resume_extract_status = 'failed'
		ORDER BY resume_uploaded_at DESC NULLS LAST, id
		LIMIT $1`, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	for rows.Next() {
		var id int64
		if err := rows.Scan(&id, &total); err != nil {
			return nil, 0, err
		}
		ids = append(ids, id)
	}
	return ids, total, rows.Err()
}
