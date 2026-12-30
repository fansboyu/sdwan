package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"englishlisten/sdwan/internal/egress"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type APIClient struct {
	baseURL string
	client  *http.Client
}

type APIError struct{ Status int }

func (e *APIError) Error() string {
	if e.Status == 401 || e.Status == 403 {
		return "凭证已失效或设备已停用，请联系企业管理员"
	}
	return fmt.Sprintf("controller request failed (HTTP %d)", e.Status)
}

func NewAPIClient(baseURL string) *APIClient {
	return &APIClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  &http.Client{Timeout: 15 * time.Second},
	}
}

type RegisterRequest struct {
	AdminToken    string `json:"admin_token"`
	Hostname      string `json:"hostname"`
	OS            string `json:"os"`
	Arch          string `json:"arch"`
	OSVersion     string `json:"os_version"`
	PublicKey     string `json:"public_key"`
	ClientVersion string `json:"client_version"`
}

type RegisterResponse struct {
	DeviceID      string `json:"device_id"`
	DeviceToken   string `json:"device_token"`
	VirtualIP     string `json:"virtual_ip"`
	ControlURL    string `json:"control_url"`
	NetmapVersion int64  `json:"netmap_version"`
}

type EndpointReport struct {
	Type    string `json:"type"`
	Address string `json:"addr"`
	Source  string `json:"source"`
	RttMs   *int32 `json:"rtt_ms,omitempty"`
}

type PollRequest struct {
	EgressReport         *egress.Report        `json:"egress_report,omitempty"`
	CurrentNetmapVersion int64                 `json:"current_netmap_version"`
	ClientVersion        string                `json:"client_version"`
	OSVersion            string                `json:"os_version"`
	Endpoints            []EndpointReport      `json:"endpoints"`
	AdvertiseRoutes      []string              `json:"advertise_routes"`
	SubnetGateways       []SubnetGatewayStatus `json:"subnet_gateways,omitempty"`
	PeerStats            []PeerStat            `json:"peer_stats,omitempty"`
	PathQuality          []PathQualityReport   `json:"path_quality,omitempty"`
	AppliedPaths         []AppliedPath         `json:"applied_paths,omitempty"`
}

type PollResponse struct {
	Upgrade struct {
		Required bool `json:"required"`
	} `json:"upgrade"`
	Egress              *egress.Plan `json:"egress,omitempty"`
	ServerTime          time.Time    `json:"server_time"`
	DeviceStatus        string       `json:"device_status"`
	NetmapVersion       int64        `json:"netmap_version"`
	NetmapChanged       bool         `json:"netmap_changed"`
	PollIntervalSeconds int          `json:"poll_interval_seconds"`
}

type Netmap struct {
	Version         int64            `json:"version"`
	OverlayCIDR     string           `json:"overlay_cidr"`
	Self            NetmapSelf       `json:"self"`
	Peers           []NetmapPeer     `json:"peers"`
	BootstrapPeer   *NetmapPeer      `json:"bootstrap_peer,omitempty"`
	PathMode        string           `json:"path_mode"`
	RelayPolicy     string           `json:"relay_policy"`
	RelayCandidates []RelayCandidate `json:"relay_candidates,omitempty"`
	PathGeneration  int64            `json:"path_generation"`
	PathAssignments []PathAssignment `json:"path_assignments,omitempty"`
}

type RelayCandidate struct {
	RelayID   string `json:"relay_id"`
	Name      string `json:"name"`
	PublicKey string `json:"public_key"`
	VirtualIP string `json:"virtual_ip"`
	Endpoint  string `json:"endpoint"`
	Healthy   bool   `json:"healthy"`
}

type NetmapSelf struct {
	DeviceID  string `json:"device_id"`
	Hostname  string `json:"hostname"`
	VirtualIP string `json:"virtual_ip"`
	PublicKey string `json:"public_key"`
	SiteRole  string `json:"site_role"`
}

type NetmapPeer struct {
	DeviceID            string   `json:"device_id"`
	Hostname            string   `json:"hostname"`
	VirtualIP           string   `json:"virtual_ip"`
	PublicKey           string   `json:"public_key"`
	AllowedIPs          []string `json:"allowed_ips"`
	Endpoints           []string `json:"endpoints"`
	PersistentKeepalive int      `json:"persistent_keepalive"`
	PathRole            string   `json:"path_role,omitempty"`
	PathActive          bool     `json:"path_active,omitempty"`
}

type PeerStat struct {
	PublicKey       string     `json:"public_key"`
	Endpoint        string     `json:"-"`
	LatestHandshake *time.Time `json:"latest_handshake_at,omitempty"`
	RxBytes         int64      `json:"rx_bytes"`
	TxBytes         int64      `json:"tx_bytes"`
}

type AppliedPath struct {
	ClientDeviceID     string `json:"client_device_id"`
	Generation         int64  `json:"generation"`
	EffectivePath      string `json:"effective_path"`
	EffectiveRelayID   string `json:"effective_relay_id,omitempty"`
	VerificationStatus string `json:"verification_status"`
	VerificationError  string `json:"verification_error,omitempty"`
}

type PathQualityReport struct {
	PeerDeviceID      string     `json:"peer_device_id"`
	PathType          string     `json:"path_type"`
	CurrentPath       bool       `json:"current_path"`
	Endpoint          string     `json:"endpoint"`
	LatestHandshakeAt *time.Time `json:"latest_handshake_at,omitempty"`
	RxBytes           int64      `json:"rx_bytes"`
	TxBytes           int64      `json:"tx_bytes"`
	LastRxAt          *time.Time `json:"last_rx_at,omitempty"`
	FailCount         int32      `json:"fail_count"`
	LastOKAt          *time.Time `json:"last_ok_at,omitempty"`
	LastFailedAt      *time.Time `json:"last_failed_at,omitempty"`
}
type PathAssignment struct {
	ClientDeviceID     string     `json:"client_device_id"`
	PeerVirtualIP      string     `json:"peer_virtual_ip"`
	DesiredPath        string     `json:"desired_path"`
	State              string     `json:"state"`
	Generation         int64      `json:"generation"`
	VerifiedPath       string     `json:"verified_path"`
	VerifiedGeneration int64      `json:"verified_generation"`
	VerificationState  string     `json:"verification_state"`
	VerificationError  string     `json:"verification_error"`
	VerifiedAt         *time.Time `json:"verified_at,omitempty"`
}

func (c *APIClient) Register(ctx context.Context, req RegisterRequest) (RegisterResponse, error) {
	var resp RegisterResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/devices/register", "", req, &resp)
	return resp, err
}

func (c *APIClient) Poll(ctx context.Context, token string, req PollRequest) (PollResponse, error) {
	var resp PollResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/devices/poll", token, req, &resp)
	return resp, err
}

func (c *APIClient) Netmap(ctx context.Context, token string) (Netmap, error) {
	var resp Netmap
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/netmap", token, nil, &resp)
	return resp, err
}

func (c *APIClient) doJSON(ctx context.Context, method, path, token string, body any, target any) error {
	var reader *bytes.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errPayload struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&errPayload)
		if errPayload.Error == "" {
			errPayload.Error = resp.Status
		}
		return &APIError{Status: resp.StatusCode}
	}
	if target == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(target)
}
