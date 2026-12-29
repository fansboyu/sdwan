package main

import (
	"englishlisten/sdwan/internal/agent"
	"testing"
)

func TestBusinessDestination(t *testing.T) {
	cfg := agent.Config{ControllerURL: "https://203.0.113.4", LastNetmap: &agent.Netmap{Self: agent.NetmapSelf{SiteRole: "main_site"}, Peers: []agent.NetmapPeer{{Endpoints: []string{"198.51.100.2:41641"}}}}}
	for _, target := range []string{"0.0.0.0/0", "203.0.113.4", "198.51.100.2", "100.64.0.1", "127.0.0.1", "10.0.0.1", "::1", "169.254.1.2", "224.0.0.1", "example.com", "198.51.100.10/24"} {
		if _, err := businessDestination(cfg, target); err == nil {
			t.Errorf("accepted %s", target)
		}
	}
	if cidr, err := businessDestination(cfg, "198.51.100.10"); err != nil || cidr != "198.51.100.10/32" {
		t.Fatal(cidr, err)
	}
}
