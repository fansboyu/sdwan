package sqlc

import (
	"context"
	"englishlisten/sdwan/internal/egress"
	"errors"
	"github.com/jackc/pgx/v5"
)

func (q *Queries) LockEgress(ctx context.Context, uid string) error {
	_, err := q.db.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 20261229))", uid)
	return err
}

func (q *Queries) Egress(ctx context.Context, uid string) (egress.Plan, error) {
	var p egress.Plan
	err := q.db.QueryRow(ctx, "SELECT hub_id,revision,policies,report,reported_at FROM business_egress WHERE user_id=$1", uid).Scan(&p.Hub, &p.Revision, &p.Policies, &p.Report, &p.ReportedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return p, err
}
func (q *Queries) SetEgress(ctx context.Context, uid string, p egress.Plan) error {
	tag, err := q.db.Exec(ctx, `INSERT INTO business_egress(user_id,hub_id,revision,policies) VALUES($1,$2,1,$3)
 ON CONFLICT(user_id) DO UPDATE SET hub_id=$2,revision=business_egress.revision+1,policies=$3,report=NULL,reported_at=NULL
 WHERE business_egress.revision=$4`, uid, p.Hub, p.Policies, p.Revision)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("策略已更新，请刷新")
	}
	return q.BumpNetmapVersion(ctx, uid)
}
func (q *Queries) ReportEgress(ctx context.Context, uid, hub string, r *egress.Report) error {
	tag, err := q.db.Exec(ctx, `UPDATE business_egress SET report=$4,reported_at=now() WHERE user_id=$1 AND hub_id=$2 AND revision=$3 AND report IS DISTINCT FROM $4`, uid, hub, r.Revision, r)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		return q.BumpNetmapVersion(ctx, uid)
	}
	_, err = q.db.Exec(ctx, `UPDATE business_egress SET reported_at=now() WHERE user_id=$1 AND hub_id=$2 AND revision=$3 AND report=$4`, uid, hub, r.Revision, r)
	return err
}
