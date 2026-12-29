package app

import (
	"englishlisten/sdwan/internal/storage/sqlc"
	"testing"
)

func TestResourceTargetScope(t *testing.T) {
	routes := []sqlc.SubnetRoute{{Cidr: "192.168.50.0/24"}}
	if !resourceInRoutes("192.168.50.10:443", routes) {
		t.Fatal("approved service rejected")
	}
	for _, target := range []string{"192.168.60.10:443", "127.0.0.1:22", "169.254.169.254:80", "8.8.8.8:443", "192.168.50.10:0", "name.example:80", "192.168.50.10"} {
		if resourceInRoutes(target, routes) {
			t.Fatal("accepted", target)
		}
	}
}
