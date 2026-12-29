package app

import (
	"context"
	"englishlisten/sdwan/internal/storage/sqlc"
	"errors"
	"github.com/segmentio/ksuid"
	"net/netip"
	"strings"
)

func resourceInRoutes(target string, routes []sqlc.SubnetRoute) bool {
	addr, err := netip.ParseAddrPort(target)
	if err != nil || !addr.Addr().Is4() || !addr.Addr().IsPrivate() || addr.Port() == 0 {
		return false
	}
	for _, route := range routes {
		if p, e := netip.ParsePrefix(route.Cidr); e == nil && p.Contains(addr.Addr()) {
			return true
		}
	}
	return false
}

func (s *Service) resourceRoutes(ctx context.Context, uid string) ([]sqlc.SubnetRoute, error) {
	routes, err := s.store.Queries.ListActiveSubnetRoutesByUser(ctx, uid)
	if err != nil {
		return nil, err
	}
	devices, err := s.store.Queries.ListDevicesByUser(ctx, uid)
	if err != nil {
		return nil, err
	}
	allowed := map[string]bool{}
	for _, d := range devices {
		allowed[d.ID] = d.Status == "active" && d.SiteRole == siteRoleMain
	}
	var result []sqlc.SubnetRoute
	for _, r := range routes {
		if allowed[r.DeviceID] {
			result = append(result, r)
		}
	}
	return result, nil
}

func (s *Service) Resources(ctx context.Context, uid string) ([]sqlc.Resource, error) {
	result, err := s.store.Queries.Resources(ctx, uid)
	if err != nil {
		return nil, err
	}
	routes, err := s.resourceRoutes(ctx, uid)
	if err != nil {
		return nil, err
	}
	for i := range result {
		result[i].RouteActive = resourceInRoutes(result[i].Target, routes)
	}
	return result, nil
}
func (s *Service) DeviceResources(ctx context.Context, token string) ([]sqlc.Resource, error) {
	d, err := s.deviceFromToken(ctx, token)
	if err != nil {
		return nil, err
	}
	result, err := s.Resources(ctx, d.UserID)
	if err != nil {
		return nil, err
	}
	visible := []sqlc.Resource{}
	for _, r := range result {
		if r.RouteActive {
			visible = append(visible, r)
		}
	}
	return visible, nil
}
func (s *Service) CreateResource(ctx context.Context, user sqlc.User, r sqlc.Resource) error {
	r.Name = strings.TrimSpace(r.Name)
	if r.Name == "" || len(r.Name) > 80 {
		return errors.New("资源名称应为 1-80 字节")
	}
	routes, err := s.resourceRoutes(ctx, user.ID)
	if err != nil {
		return err
	}
	if !resourceInRoutes(r.Target, routes) {
		return errors.New("目标必须是已批准的 Hub 私网 IPv4:端口")
	}
	r.ID = "res_" + ksuid.New().String()
	return s.store.WithTx(ctx, func(q *sqlc.Queries) error {
		if err := q.LockEgress(ctx, user.ID); err != nil {
			return err
		}
		existing, err := q.Resources(ctx, user.ID)
		if err != nil {
			return err
		}
		if len(existing) >= 100 {
			return errors.New("最多登记 100 个资源")
		}
		for _, x := range existing {
			if x.Target == r.Target {
				return errors.New("目标已存在")
			}
		}
		return q.CreateResource(ctx, user.ID, r)
	})
}
func (s *Service) DeleteResource(ctx context.Context, user sqlc.User, id string) error {
	return s.store.Queries.DeleteResource(ctx, user.ID, id)
}
