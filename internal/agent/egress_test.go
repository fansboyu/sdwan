package agent

import (
	"strings"
	"testing"
)

func TestEgressEndpointOutsideTunnel(t *testing.T) {
	peer := NetmapPeer{PublicKey: "peer", AllowedIPs: []string{"192.168.250.0/24", "198.51.100.10/32"}, Endpoints: []string{"192.168.250.2:41641", "198.51.100.10:41641", "10.254.10.10:41641"}}
	s, err := RenderWireGuardConfig(WGRenderInput{PrivateKey: "key", VirtualIP: "100.64.240.3", Netmap: Netmap{Peers: []NetmapPeer{peer}}})
	if err != nil || !strings.Contains(s, "Endpoint = 10.254.10.10:41641") {
		t.Fatal(err, s)
	}
}
