package sqlc

import (
	"context"
	"time"
)

type Enrollment struct {
	Owner          string     `json:"owner"`
	Purpose        string     `json:"purpose"`
	DeviceID       *string    `json:"device_id"`
	RegisteredName string     `json:"registered_name"`
	ID             string     `json:"id"`
	ExpiresAt      time.Time  `json:"expires_at"`
	UsedAt         *time.Time `json:"used_at"`
	RevokedAt      *time.Time `json:"revoked_at"`
}

func (q *Queries) CreateEnrollment(ctx context.Context, id, user, hash, owner, purpose string) (Enrollment, error) {
	item := Enrollment{ID: id, Owner: owner, Purpose: purpose}
	err := q.db.QueryRow(ctx, `INSERT INTO device_enrollments(id,user_id,token_hash,owner_label,purpose,expires_at)
VALUES ($1,$2,$3,$4,$5,now()+interval '30 minutes') RETURNING expires_at`, id, user, hash, owner, purpose).Scan(&item.ExpiresAt)
	return item, err
}

func (q *Queries) ListEnrollments(ctx context.Context, user string) ([]Enrollment, error) {
	rows, err := q.db.Query(ctx, `SELECT id,expires_at,used_at,revoked_at,owner_label,purpose,device_id,registered_name FROM device_enrollments WHERE user_id=$1 ORDER BY expires_at DESC`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Enrollment{}
	for rows.Next() {
		var item Enrollment
		if err := rows.Scan(&item.ID, &item.ExpiresAt, &item.UsedAt, &item.RevokedAt, &item.Owner, &item.Purpose, &item.DeviceID, &item.RegisteredName); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (q *Queries) BindEnrollment(ctx context.Context, hash, user, device string) error {
	_, err := q.db.Exec(ctx, `UPDATE device_enrollments e SET device_id=d.id,registered_name=d.hostname FROM devices d
 WHERE e.token_hash=$1 AND e.user_id=$2 AND d.id=$3 AND d.user_id=e.user_id`, hash, user, device)
	return err
}

func (q *Queries) ChangeClientStatus(ctx context.Context, user, id, from, to string) (bool, error) {
	tag, err := q.db.Exec(ctx, `UPDATE devices SET status=$4 WHERE user_id=$1 AND id=$2 AND status=$3 AND site_role='client'`, user, id, from, to)
	return tag.RowsAffected() == 1, err
}

func (q *Queries) RevokeEnrollment(ctx context.Context, user, id string) (bool, error) {
	tag, err := q.db.Exec(ctx, `UPDATE device_enrollments SET revoked_at=now() WHERE user_id=$1 AND id=$2 AND used_at IS NULL AND revoked_at IS NULL AND expires_at>now()`, user, id)
	return tag.RowsAffected() == 1, err
}

func (q *Queries) ConsumeEnrollment(ctx context.Context, hash string) (string, error) {
	var user string
	err := q.db.QueryRow(ctx, `UPDATE device_enrollments SET used_at=now() WHERE token_hash=$1 AND used_at IS NULL AND revoked_at IS NULL AND expires_at>now() RETURNING user_id`, hash).Scan(&user)
	return user, err
}

func (q *Queries) LockDeviceEnrollment(ctx context.Context, user string) error {
	_, err := q.db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 20261123))`, user)
	return err
}
