package app

import (
	"context"

	"englishlisten/sdwan/internal/storage/sqlc"
	"github.com/segmentio/ksuid"
)

func recordAdminAudit(ctx context.Context, q *sqlc.Queries, userID, action string, detail any) error {
	return q.InsertAuditLog(ctx, "aud_"+ksuid.New().String(), userID, "admin", userID, action, detail)
}
