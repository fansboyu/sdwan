package sqlc

import (
	"context"
	"encoding/json"
	"time"
)

type AuditLog struct {
	ID        string          `json:"id"`
	ActorType string          `json:"actor_type"`
	ActorID   string          `json:"actor_id"`
	Action    string          `json:"action"`
	Detail    json.RawMessage `json:"detail"`
	CreatedAt time.Time       `json:"created_at"`
}

func (q *Queries) InsertAuditLog(ctx context.Context, id, userID, actorType, actorID, action string, detail any) error {
	encoded, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	_, err = q.db.Exec(ctx, `INSERT INTO audit_logs (id, user_id, actor_type, actor_id, action, detail_json)
VALUES ($1, $2, $3, $4, $5, $6::jsonb)`, id, userID, actorType, actorID, action, string(encoded))
	return err
}

func (q *Queries) ListAuditLogsByUser(ctx context.Context, userID string, limit int32) ([]AuditLog, error) {
	rows, err := q.db.Query(ctx, `SELECT id, actor_type, actor_id, action, detail_json, created_at
FROM audit_logs WHERE user_id = $1 ORDER BY created_at DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]AuditLog, 0)
	for rows.Next() {
		var item AuditLog
		var detail []byte
		if err := rows.Scan(&item.ID, &item.ActorType, &item.ActorID, &item.Action, &detail, &item.CreatedAt); err != nil {
			return nil, err
		}
		item.Detail = append(item.Detail[:0], detail...)
		items = append(items, item)
	}
	return items, rows.Err()
}
