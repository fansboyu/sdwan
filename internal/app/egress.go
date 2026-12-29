package app

import (
	"context"
	"englishlisten/sdwan/internal/egress"
	"englishlisten/sdwan/internal/storage/sqlc"
	"fmt"
	"net/netip"
)

func (s *Service) Egress(ctx context.Context, user sqlc.User) (egress.Plan, error) {
	return s.store.Queries.Egress(ctx, user.ID)
}
func (s *Service) egressDevices(ctx context.Context, uid string) (string, map[string]string, error) {
	devices, err := s.store.Queries.ListDevicesByUser(ctx, uid)
	sources := map[string]string{}
	hub := ""
	for _, d := range devices {
		if d.Status != "active" {
			continue
		}
		if d.SiteRole == siteRoleMain {
			hub = d.ID
		} else {
			sources[d.ID] = d.VirtualIP
		}
	}
	return hub, sources, err
}
func (s *Service) SaveEgress(ctx context.Context, user sqlc.User, p egress.Plan) error {
	hub, sources, err := s.egressDevices(ctx, user.ID)
	if err != nil {
		return err
	}
	if hub == "" {
		return fmt.Errorf("请先设置主站点")
	}
	p.Hub = hub
	if err := egress.Validate(p.Policies, sources); err != nil {
		return err
	}
	if p.Policies == nil {
		p.Policies = []egress.Policy{}
	}
	return s.store.WithTx(ctx, func(q *sqlc.Queries) error {
		if err := q.LockEgress(ctx, user.ID); err != nil {
			return err
		}
		if len(p.Policies) > 0 {
			routes, err := q.ListActiveSubnetRoutesByUser(ctx, user.ID)
			if err != nil {
				return err
			}
			for _, r := range routes {
				if c, e := netip.ParsePrefix(r.Cidr); e == nil && !c.Addr().IsPrivate() {
					return fmt.Errorf("请先撤销旧版外部路由 %s，避免绕过设备授权", r.Cidr)
				}
			}
		}
		return q.SetEgress(ctx, user.ID, p)
	})
}
func (s *Service) hubEgress(ctx context.Context, d sqlc.Device, r *egress.Report) (*egress.Plan, error) {
	if d.SiteRole != siteRoleMain {
		return nil, nil
	}
	p, err := s.store.Queries.Egress(ctx, d.UserID)
	if err != nil || p.Hub != d.ID {
		return nil, err
	}
	_, p.Sources, err = s.egressDevices(ctx, d.UserID)
	if err != nil {
		return nil, err
	}
	if r != nil && r.Revision == p.Revision && len(r.Results) == len(p.Policies) {
		seen := map[string]bool{}
		for i, row := range r.Results {
			policy := p.Policies[i]
			if len(row.IPs) > 16 || len(row.Reason) > 256 || row.Line != "" && row.Line != policy.Primary && row.Line != policy.Backup {
				return &p, nil
			}
			for _, ip := range row.IPs {
				blocked, duplicate := seen[ip]
				if !egress.External(ip) || (duplicate && (!blocked || row.Line != "")) || egress.External(policy.Target) && policy.Target != ip {
					return &p, nil
				}
				seen[ip] = row.Line == ""
			}
		}
		err = s.store.WithTx(ctx, func(q *sqlc.Queries) error { return q.ReportEgress(ctx, d.UserID, d.ID, r) })
		p.Report = r
	}
	return &p, err
}
