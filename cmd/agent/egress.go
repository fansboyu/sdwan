package main

import (
	"flag"
	"fmt"
	"net"
	"net/netip"
	"net/url"

	"englishlisten/sdwan/internal/agent"
)

func businessDestination(cfg agent.Config, target string) (string, error) {
	ip, err := netip.ParseAddr(target)
	if err != nil || !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.As4()[0] == 0 || ip.As4()[0] >= 240 || netip.MustParsePrefix("100.64.0.0/10").Contains(ip) {
		return "", fmt.Errorf("expected a single external IPv4 address")
	}
	m := cfg.LastNetmap
	if m == nil || m.Self.SiteRole != "main_site" {
		return "", fmt.Errorf("sync as main site first")
	}
	u, err := url.Parse(cfg.ControllerURL)
	if err != nil || u.Hostname() == "" {
		return "", fmt.Errorf("invalid controller URL")
	}
	hosts := []string{u.Hostname()}
	add := func(ep string) {
		if h, _, err := net.SplitHostPort(ep); err == nil {
			hosts = append(hosts, h)
		}
	}
	peers := append([]agent.NetmapPeer{}, m.Peers...)
	if m.BootstrapPeer != nil {
		peers = append(peers, *m.BootstrapPeer)
	}
	for _, p := range peers {
		for _, ep := range p.Endpoints {
			add(ep)
		}
	}
	for _, r := range m.RelayCandidates {
		add(r.Endpoint)
	}
	for _, h := range hosts {
		ips, err := net.LookupIP(h)
		if err != nil {
			return "", fmt.Errorf("cannot verify endpoint %s: %w", h, err)
		}
		for _, a := range ips {
			if a.String() == target {
				return "", fmt.Errorf("target conflicts with control or transport endpoint")
			}
		}
	}
	for _, c := range cfg.AdvertiseRoutes {
		if p, e := netip.ParsePrefix(c); e == nil && p.Contains(ip) && p.Bits() != 32 {
			return "", fmt.Errorf("already covered by %s", c)
		}
	}
	return target + "/32", nil
}

func runBusinessEgress(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("expected enable, status or disable")
	}
	fs := flag.NewFlagSet("business-egress", flag.ContinueOnError)
	path := fs.String("config", agent.DefaultConfigPath, "agent config")
	target := fs.String("target", "", "fixed IPv4 destination")
	out := fs.String("out-interface", "", "expected outgoing interface")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	cfg, err := agent.LoadConfig(*path)
	if err != nil {
		return err
	}
	cidr := *target + "/32"
	var opts agent.SubnetGatewayOptions
	for _, g := range cfg.SubnetGateways {
		if g.LANCIDR == cidr && g.BusinessEgress {
			opts = g
		}
	}
	var status agent.SubnetGatewayStatus
	switch args[0] {
	case "enable":
		if _, err := businessDestination(cfg, *target); err != nil {
			return err
		}
		if cfg.LastNetmap.OverlayCIDR == "" {
			return fmt.Errorf("missing tenant overlay")
		}
		if !opts.BusinessEgress {
			for _, c := range cfg.AdvertiseRoutes {
				if c == cidr {
					return fmt.Errorf("existing route %s is not managed by business-egress", c)
				}
			}
			opts = agent.SubnetGatewayOptions{BusinessEgress: true, LANCIDR: cidr, OverlayCIDR: cfg.LastNetmap.OverlayCIDR, WGInterface: cfg.InterfaceName, OutInterface: *out}
		} else if *out != "" && *out != opts.OutInterface {
			return fmt.Errorf("disable old interface first")
		}
		status, err = agent.EnableSubnetGateway(opts)
		if err == nil {
			opts.OutInterface = status.OutInterface
			if err = saveGatewayOptions(*path, opts); err != nil {
				return fmt.Errorf("gateway applied but config save failed: %w", err)
			}
		}
	case "status", "disable":
		if !opts.BusinessEgress {
			return fmt.Errorf("no managed business route %s", cidr)
		}
		if args[0] == "status" {
			status, err = agent.CheckSubnetGatewayStatus(opts)
		} else {
			opts.KeepForwarding = len(cfg.SubnetGateways) > 1
			status, err = agent.DisableSubnetGateway(opts)
			if err == nil {
				err = removeSubnetGatewayConfig(*path, cidr)
			}
		}
	default:
		return fmt.Errorf("unknown business-egress action")
	}
	printJSON(status)
	return err
}
