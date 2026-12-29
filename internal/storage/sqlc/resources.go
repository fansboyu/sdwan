package sqlc

import (
	"context"
	"time"
)

type Resource struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Target      string    `json:"target"`
	CreatedAt   time.Time `json:"created_at"`
	RouteActive bool      `json:"route_active"`
}

func (q *Queries) Resources(ctx context.Context, uid string) ([]Resource, error) {
	rows, err := q.db.Query(ctx, "SELECT id,name,target,created_at FROM resources WHERE user_id=$1 ORDER BY created_at", uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Resource{}
	for rows.Next() {
		var r Resource
		if err := rows.Scan(&r.ID, &r.Name, &r.Target, &r.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}
func (q *Queries) CreateResource(ctx context.Context, uid string, r Resource) error {
	_, err := q.db.Exec(ctx, "INSERT INTO resources(id,user_id,name,target) VALUES($1,$2,$3,$4)", r.ID, uid, r.Name, r.Target)
	return err
}
func (q *Queries) DeleteResource(ctx context.Context, uid, id string) error {
	_, err := q.db.Exec(ctx, "DELETE FROM resources WHERE id=$1 AND user_id=$2", id, uid)
	return err
}
