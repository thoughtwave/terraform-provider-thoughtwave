package provider

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

// pollInterval/pollTimeout govern CreateServer's wait for provisioning to
// finish. Server VMs clone a squashfs template, run cloud-init, then boot --
// minutes, not seconds, per the "end-to-end provisioning test complete"
// product note; 15 minutes is a generous ceiling, not a typical wait.
const (
	serverPollInterval = 10 * time.Second
	serverPollTimeout  = 15 * time.Minute
)

// Client is a minimal HTTP client for the ThoughtWave REST API.
type Client struct {
	APIURL string
	APIKey string
	http   *http.Client
}

func NewClient(apiURL, apiKey string) *Client {
	return &Client{
		APIURL: apiURL,
		APIKey: apiKey,
		http:   &http.Client{Timeout: 30 * time.Second},
	}
}

// APIError carries the real HTTP status alongside the message, so callers
// can branch on specific codes (e.g. 409 "only tunnel on this plan") instead
// of string-matching fmt.Errorf's flattened text.
type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("thoughtwave API: %d %s", e.StatusCode, e.Message)
}

func (c *Client) do(method, path string, body interface{}, out interface{}) error {
	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequest(method, c.APIURL+path, bodyReader)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("request %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode >= 400 {
		var apiErr struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(respBody, &apiErr)
		msg := apiErr.Error
		if msg == "" {
			msg = apiErr.Message
		}
		if msg == "" {
			msg = string(respBody)
		}
		return &APIError{StatusCode: resp.StatusCode, Message: fmt.Sprintf("%s %s: %s", method, path, msg)}
	}

	if out != nil && len(respBody) > 0 {
		if err := json.Unmarshal(respBody, out); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}
	return nil
}

// --- Types ---

// oauthAppRaw mirrors GET /api/oauth/apps[/[id]]'s response shape, where
// redirectUris comes back as a JSON-encoded string column, not a real array.
type oauthAppRaw struct {
	ID           int    `json:"id"`
	ClientID     string `json:"clientId"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	RedirectURIs string `json:"redirectUris"` // JSON-encoded array, see note above
	Scopes       string `json:"scopes"`       // space-separated
	LogoURL      string `json:"logoUrl"`
	WebsiteURL   string `json:"websiteUrl"`
	Active       bool   `json:"active"`
	Trusted      bool   `json:"trusted"`
	CreatedAt    string `json:"createdAt"`
}

// OAuthApp is the normalized shape the resource code works with --
// RedirectURIs already decoded to a real []string.
type OAuthApp struct {
	ID           int
	ClientID     string
	Name         string
	Description  string
	RedirectURIs []string
	Scopes       string
	LogoURL      string
	WebsiteURL   string
	Active       bool
	Trusted      bool
	CreatedAt    string
}

func (raw *oauthAppRaw) normalize() (*OAuthApp, error) {
	var uris []string
	if raw.RedirectURIs != "" {
		if err := json.Unmarshal([]byte(raw.RedirectURIs), &uris); err != nil {
			return nil, fmt.Errorf("decode redirectUris %q: %w", raw.RedirectURIs, err)
		}
	}
	return &OAuthApp{
		ID:           raw.ID,
		ClientID:     raw.ClientID,
		Name:         raw.Name,
		Description:  raw.Description,
		RedirectURIs: uris,
		Scopes:       raw.Scopes,
		LogoURL:      raw.LogoURL,
		WebsiteURL:   raw.WebsiteURL,
		Active:       raw.Active,
		Trusted:      raw.Trusted,
		CreatedAt:    raw.CreatedAt,
	}, nil
}

type CreateOAuthAppRequest struct {
	Name         string   `json:"name"`
	Description  string   `json:"description,omitempty"`
	RedirectURIs []string `json:"redirectUris"`
	Scopes       string   `json:"scopes,omitempty"`
	LogoURL      string   `json:"logoUrl,omitempty"`
	WebsiteURL   string   `json:"websiteUrl,omitempty"`
}

type CreateOAuthAppResponse struct {
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
}

type UpdateOAuthAppRequest struct {
	Name         *string  `json:"name,omitempty"`
	Description  *string  `json:"description,omitempty"`
	RedirectURIs []string `json:"redirectUris,omitempty"`
	Scopes       *string  `json:"scopes,omitempty"`
	LogoURL      *string  `json:"logoUrl,omitempty"`
	WebsiteURL   *string  `json:"websiteUrl,omitempty"`
	Active       *bool    `json:"active,omitempty"`
}

// --- OAuth app CRUD ---
//
// POST /api/oauth/apps only returns {clientId, clientSecret} -- no numeric
// id. Every other route (/api/oauth/apps/{id}, its PATCH/DELETE, and
// rotate-secret) is keyed by the numeric id instead, so CreateOAuthApp
// looks the new app up by clientId right after creating it to learn that id.

func (c *Client) CreateOAuthApp(req CreateOAuthAppRequest) (*OAuthApp, string, error) {
	var created CreateOAuthAppResponse
	if err := c.do("POST", "/api/oauth/apps", req, &created); err != nil {
		return nil, "", err
	}

	apps, err := c.ListOAuthApps()
	if err != nil {
		return nil, "", fmt.Errorf("app created (client_id=%s) but failed to look up its id: %w", created.ClientID, err)
	}
	for _, app := range apps {
		if app.ClientID == created.ClientID {
			return app, created.ClientSecret, nil
		}
	}
	return nil, "", fmt.Errorf("app created (client_id=%s) but not found in subsequent list", created.ClientID)
}

func (c *Client) ListOAuthApps() ([]*OAuthApp, error) {
	var resp struct {
		Apps []oauthAppRaw `json:"apps"`
	}
	if err := c.do("GET", "/api/oauth/apps", nil, &resp); err != nil {
		return nil, err
	}
	out := make([]*OAuthApp, 0, len(resp.Apps))
	for i := range resp.Apps {
		app, err := resp.Apps[i].normalize()
		if err != nil {
			return nil, err
		}
		out = append(out, app)
	}
	return out, nil
}

func (c *Client) GetOAuthApp(id int) (*OAuthApp, error) {
	var raw oauthAppRaw
	if err := c.do("GET", "/api/oauth/apps/"+strconv.Itoa(id), nil, &raw); err != nil {
		return nil, err
	}
	return raw.normalize()
}

func (c *Client) UpdateOAuthApp(id int, req UpdateOAuthAppRequest) error {
	return c.do("PATCH", "/api/oauth/apps/"+strconv.Itoa(id), req, nil)
}

func (c *Client) DeleteOAuthApp(id int) error {
	// The API deactivates (active=false) rather than hard-deleting -- see
	// the resource's Delete method for why that's treated as sufficient here.
	return c.do("DELETE", "/api/oauth/apps/"+strconv.Itoa(id), nil, nil)
}

func (c *Client) RotateOAuthAppSecret(id int) (string, error) {
	var resp struct {
		ClientSecret string `json:"clientSecret"`
	}
	if err := c.do("POST", "/api/oauth/apps/"+strconv.Itoa(id)+"/rotate-secret", nil, &resp); err != nil {
		return "", err
	}
	return resp.ClientSecret, nil
}

// --- BGP Tunnels ---
//
// Creation is POST /api/v1/bgp-tunnels (returns {serviceId, tunnelId}).
// Everything else -- read, prefix/ASN/bandwidth updates, removal -- goes
// through /api/services/{serviceId}/bgp, which isn't under /v1/ yet but is
// real and already scope-gated (bgp:manage). That route is keyed by
// service id and returns/accepts an array of sibling tunnels, since one
// service can hold up to 5 -- BgpTunnel below is the one entry this
// resource cares about, picked out of that array by tunnel id.

type CreateBgpTunnelRequest struct {
	Tier              string   `json:"tier"`
	CustomerAsn       int      `json:"customerAsn,omitempty"`
	Prefixes          []string `json:"prefixes,omitempty"`
	CustomerPublicKey string   `json:"customerPublicKey,omitempty"`
}

type CreateBgpTunnelResponse struct {
	ServiceID int `json:"serviceId"`
	TunnelID  int `json:"tunnelId"`
}

type BgpTunnel struct {
	ID                    int      `json:"id"`
	ServiceID             int      `json:"serviceId"`
	WgPublicKey           string   `json:"wgPublicKey"`
	CustomerPublicKey     string   `json:"customerPublicKey"`
	TunnelIpServer        string   `json:"tunnelIpServer"`
	TunnelIpCustomer      string   `json:"tunnelIpCustomer"`
	ListenPort            int      `json:"listenPort"`
	ServerAsn             int      `json:"serverAsn"`
	CustomerAsn           int      `json:"customerAsn"`
	AnnouncedPrefixes     []string `json:"announcedPrefixes"`
	Ipv6Allocation        string   `json:"ipv6Allocation"`
	CommitMbps            int      `json:"commitMbps"`
	BgpState              string   `json:"bgpState"`
	Status                string   `json:"status"`
	ServerEndpoint        string   `json:"serverEndpoint"`
	HasDownloadableConfig bool     `json:"hasDownloadableConfig"`
}

func (c *Client) CreateBgpTunnel(req CreateBgpTunnelRequest) (*CreateBgpTunnelResponse, error) {
	var resp CreateBgpTunnelResponse
	if err := c.do("POST", "/api/v1/bgp-tunnels", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// GetBgpTunnel finds one tunnel (by id) within its service's sibling list.
// Returns (nil, nil) if the service has no tunnel with that id -- callers
// treat that the same as a 404, not an error.
func (c *Client) GetBgpTunnel(serviceID, tunnelID int) (*BgpTunnel, error) {
	var resp struct {
		Tunnels []BgpTunnel `json:"tunnels"`
	}
	if err := c.do("GET", "/api/services/"+strconv.Itoa(serviceID)+"/bgp", nil, &resp); err != nil {
		return nil, err
	}
	for i := range resp.Tunnels {
		if resp.Tunnels[i].ID == tunnelID {
			return &resp.Tunnels[i], nil
		}
	}
	return nil, nil
}

func (c *Client) UpdateBgpTunnelPrefixes(serviceID, tunnelID int, prefixes []string) error {
	return c.do("PUT", "/api/services/"+strconv.Itoa(serviceID)+"/bgp", map[string]interface{}{
		"action": "updatePrefixes", "tunnelId": tunnelID, "prefixes": prefixes,
	}, nil)
}

func (c *Client) UpdateBgpTunnelAsn(serviceID, tunnelID, customerAsn int) error {
	return c.do("PUT", "/api/services/"+strconv.Itoa(serviceID)+"/bgp", map[string]interface{}{
		"action": "updateAsn", "tunnelId": tunnelID, "customerAsn": customerAsn,
	}, nil)
}

func (c *Client) UpdateBgpTunnelBandwidth(serviceID, tunnelID, commitMbps int) error {
	return c.do("PUT", "/api/services/"+strconv.Itoa(serviceID)+"/bgp", map[string]interface{}{
		"action": "updateBandwidth", "tunnelId": tunnelID, "commitMbps": commitMbps,
	}, nil)
}

// UpdateBgpTunnelCustomerKey has no "action" field -- the server route
// dispatches this one on the presence of customerPublicKey alone (no
// action string needed), unlike updateAsn/updatePrefixes/updateBandwidth.
func (c *Client) UpdateBgpTunnelCustomerKey(serviceID, tunnelID int, customerPublicKey string) error {
	return c.do("PUT", "/api/services/"+strconv.Itoa(serviceID)+"/bgp", map[string]interface{}{
		"tunnelId": tunnelID, "customerPublicKey": customerPublicKey,
	}, nil)
}

// RemoveBgpTunnel can fail with a 409 *APIError if this is the only tunnel
// on the service -- the real API has no subscription-cancellation endpoint
// at all today (checked, not assumed: there is nothing resembling cancel
// anywhere under /api/ for any product), so that case is a genuine "can't
// do this via API yet," not a bug in this provider. Callers surface it as
// a clear error rather than silently retrying or swallowing it.
func (c *Client) RemoveBgpTunnel(serviceID, tunnelID int) error {
	return c.do("PUT", "/api/services/"+strconv.Itoa(serviceID)+"/bgp", map[string]interface{}{
		"action": "removeTunnel", "tunnelId": tunnelID,
	}, nil)
}

// --- SSH Keys ---
//
// No billing involved at all -- the simplest resource in this provider.
// No update endpoint exists (a key IS its public key material), so Update
// in the resource always goes through Delete+Create via RequiresReplace.

type SshKey struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	PublicKey   string `json:"publicKey"`
	Fingerprint string `json:"fingerprint"`
	Source      string `json:"source"`
	CreatedAt   string `json:"createdAt"`
}

type CreateSshKeyResponse struct {
	ID          int    `json:"id"`
	Fingerprint string `json:"fingerprint"`
}

func (c *Client) CreateSshKey(name, publicKey string) (*CreateSshKeyResponse, error) {
	var resp CreateSshKeyResponse
	if err := c.do("POST", "/api/ssh-keys", map[string]interface{}{
		"name": name, "publicKey": publicKey,
	}, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// GetSshKey finds one key by id within the caller's full key list -- there
// is no GET /api/ssh-keys/{id}, only GET /api/ssh-keys (all of the
// caller's keys). Returns (nil, nil) if not found, same convention as
// GetBgpTunnel.
func (c *Client) GetSshKey(id int) (*SshKey, error) {
	var resp struct {
		Keys []SshKey `json:"keys"`
	}
	if err := c.do("GET", "/api/ssh-keys", nil, &resp); err != nil {
		return nil, err
	}
	for i := range resp.Keys {
		if resp.Keys[i].ID == id {
			return &resp.Keys[i], nil
		}
	}
	return nil, nil
}

func (c *Client) DeleteSshKey(id int) error {
	return c.do("DELETE", "/api/ssh-keys/"+strconv.Itoa(id), nil, nil)
}

// --- Server VMs ---
//
// Creation is POST /api/v1/server, which charges a real recurring
// subscription off-session against the account's saved payment method and
// returns {serviceId} immediately -- provisioning (squashfs clone,
// cloud-init, boot) runs in the background. CreateServer polls
// GET /api/v1/services/{id} until status leaves "provisioning". Read/Delete
// reuse the same services/{id} endpoint the BGP tunnel's service shares.

type CreateServerRequest struct {
	Tier         string `json:"tier"`
	Hostname     string `json:"hostname,omitempty"`
	SshPublicKey string `json:"sshPublicKey,omitempty"`
	SshUser      string `json:"sshUser,omitempty"`
}

type Server struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	Status      string `json:"status"`
	Ipv4        string `json:"ipv4"`
	Ipv6        string `json:"ipv6"`
	SshUser     string `json:"sshUser"`
	Cores       int    `json:"cores"`
	MemoryMb    int    `json:"memoryMb"`
	DiskGb      int    `json:"diskGb"`
	ProxmoxNode string `json:"proxmoxNode"`
	CreatedAt   string `json:"createdAt"`
	// Reference-only: the private-VLAN NIC's MAC (to target it in your own
	// cloud-init/netplan) and your account's VLAN tag. Not something you
	// configure, and not a guaranteed-stable value across rebalancing.
	PrivateMacAddress string `json:"privateMacAddress"`
	PrivateVlanTag    *int   `json:"privateVlanTag"`
}

// CreateServer provisions a server VM and blocks until it reaches a
// terminal state ("running" or "error"), or serverPollTimeout elapses.
// Terraform resource Create calls are expected to block for the real
// result rather than return "provisioning" and make the caller re-plan.
func (c *Client) CreateServer(req CreateServerRequest) (*Server, error) {
	var created struct {
		ServiceID int `json:"serviceId"`
	}
	if err := c.do("POST", "/api/v1/server", req, &created); err != nil {
		return nil, err
	}

	deadline := time.Now().Add(serverPollTimeout)
	for {
		server, err := c.GetServer(created.ServiceID)
		if err != nil {
			return nil, fmt.Errorf("server created (id=%d) but polling its status failed: %w", created.ServiceID, err)
		}
		if server == nil {
			return nil, fmt.Errorf("server created (id=%d) but not found on subsequent read", created.ServiceID)
		}
		switch server.Status {
		case "running":
			return server, nil
		case "error":
			return nil, fmt.Errorf("server %d failed to provision (status=error) -- check the dashboard for details", created.ServiceID)
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("server %d still %q after %s -- it may still come up; re-run terraform apply to keep waiting, or check the dashboard", created.ServiceID, server.Status, serverPollTimeout)
		}
		time.Sleep(serverPollInterval)
	}
}

// GetServer returns (nil, nil) on a 404, same convention as GetBgpTunnel/GetSshKey.
func (c *Client) GetServer(id int) (*Server, error) {
	var resp struct {
		Service Server `json:"service"`
	}
	err := c.do("GET", "/api/v1/services/"+strconv.Itoa(id), nil, &resp)
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == 404 {
			return nil, nil
		}
		return nil, err
	}
	return &resp.Service, nil
}

// DeleteServer cancels the real subscription behind the server and tears
// down the VM -- see DELETE /api/v1/services/{id}'s own comments for why
// billing cancellation happens synchronously before anything else.
func (c *Client) DeleteServer(id int) error {
	return c.do("DELETE", "/api/v1/services/"+strconv.Itoa(id), nil, nil)
}

// --- ServiGrid VPS ---
//
// Creation is POST /api/v1/vps, which is wallet-metered -- no upfront
// charge, see lib/vps/metering.ts's watchdog, which bills per minute while
// it runs against the account's prepaid balance -- and returns {serviceId}
// immediately, same async-then-poll shape as CreateServer. Read/Delete
// reuse the same services/{id} endpoint every other product shares.

type CreateVpsRequest struct {
	Tier         string `json:"tier"`
	Hostname     string `json:"hostname,omitempty"`
	SshPublicKey string `json:"sshPublicKey,omitempty"`
}

type Vps struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	Status      string `json:"status"`
	Ipv4        string `json:"ipv4"`
	Ipv6        string `json:"ipv6"`
	Cores       int    `json:"cores"`
	MemoryMb    int    `json:"memoryMb"`
	DiskGb      int    `json:"diskGb"`
	ProxmoxNode string `json:"proxmoxNode"`
	CreatedAt   string `json:"createdAt"`
}

// CreateVps provisions a ServiGrid VPS and blocks until it reaches a
// terminal state ("running" or "error"), or serverPollTimeout elapses --
// same polling constants as CreateServer, no reason for a separate pair.
func (c *Client) CreateVps(req CreateVpsRequest) (*Vps, error) {
	var created struct {
		ServiceID int `json:"serviceId"`
	}
	if err := c.do("POST", "/api/v1/vps", req, &created); err != nil {
		return nil, err
	}

	deadline := time.Now().Add(serverPollTimeout)
	for {
		vps, err := c.GetVps(created.ServiceID)
		if err != nil {
			return nil, fmt.Errorf("vps created (id=%d) but polling its status failed: %w", created.ServiceID, err)
		}
		if vps == nil {
			return nil, fmt.Errorf("vps created (id=%d) but not found on subsequent read", created.ServiceID)
		}
		switch vps.Status {
		case "running":
			return vps, nil
		case "error":
			return nil, fmt.Errorf("vps %d failed to provision (status=error) -- check the dashboard for details", created.ServiceID)
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("vps %d still %q after %s -- it may still come up; re-run terraform apply to keep waiting, or check the dashboard", created.ServiceID, vps.Status, serverPollTimeout)
		}
		time.Sleep(serverPollInterval)
	}
}

// GetVps returns (nil, nil) on a 404, same convention as GetServer.
func (c *Client) GetVps(id int) (*Vps, error) {
	var resp struct {
		Service Vps `json:"service"`
	}
	err := c.do("GET", "/api/v1/services/"+strconv.Itoa(id), nil, &resp)
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == 404 {
			return nil, nil
		}
		return nil, err
	}
	return &resp.Service, nil
}

// DeleteVps tears down the VPS -- wallet-metered billing has no
// subscription to cancel first, unlike DeleteServer.
func (c *Client) DeleteVps(id int) error {
	return c.do("DELETE", "/api/v1/services/"+strconv.Itoa(id), nil, nil)
}

// --- Managed PostgreSQL ---
//
// Read/Delete reuse GetVps/DeleteVps as-is -- both already hit the generic
// /api/v1/services/{id} route, which works for any service type, Postgres
// included (a managed Postgres instance is a "vm"-typed service under the
// hood; see the site's products.ts comment on the postgres-* product keys).
// Only Create needs its own request/response shapes, since that's the one
// call that hits the Postgres-specific /api/v1/postgres endpoint and the
// one-time admin credentials only ever appear in ITS response, never on a
// later GET.

type CreatePostgresRequest struct {
	Tier         string   `json:"tier"`
	Hostname     string   `json:"hostname,omitempty"`
	AllowedCidrs []string `json:"allowedCidrs,omitempty"`
}

type PostgresCreateResult struct {
	ServiceID     int    `json:"serviceId"`
	AdminUsername string `json:"adminUsername"`
	AdminPassword string `json:"adminPassword"`
	Port          int    `json:"port"`
}

// CreatePostgres provisions a managed PostgreSQL instance and blocks until
// the underlying VM reaches a terminal state, same polling convention as
// CreateVps/CreateServer -- but note the IMPORTANT caveat documented on the
// site route itself (api/v1/postgres/route.ts, 2026-12-31): PostgreSQL
// install/config on first boot is not wired up yet, so this provisions the
// VM only. It will reach "running" like any other server VM; actually
// connecting to Postgres on it will not work until that integration lands.
func (c *Client) CreatePostgres(req CreatePostgresRequest) (*PostgresCreateResult, *Vps, error) {
	var created PostgresCreateResult
	if err := c.do("POST", "/api/v1/postgres", req, &created); err != nil {
		return nil, nil, err
	}

	deadline := time.Now().Add(serverPollTimeout)
	for {
		vps, err := c.GetVps(created.ServiceID)
		if err != nil {
			return nil, nil, fmt.Errorf("postgres instance created (id=%d) but polling its status failed: %w", created.ServiceID, err)
		}
		if vps == nil {
			return nil, nil, fmt.Errorf("postgres instance created (id=%d) but not found on subsequent read", created.ServiceID)
		}
		switch vps.Status {
		case "running":
			return &created, vps, nil
		case "error":
			return nil, nil, fmt.Errorf("postgres instance %d failed to provision (status=error) -- check the dashboard for details", created.ServiceID)
		}
		if time.Now().After(deadline) {
			return nil, nil, fmt.Errorf("postgres instance %d still %q after %s -- it may still come up; re-run terraform apply to keep waiting, or check the dashboard", created.ServiceID, vps.Status, serverPollTimeout)
		}
		time.Sleep(serverPollInterval)
	}
}

// --- Service power actions (shared by Server and VPS resources) ---
//
// POST /api/v1/services/{id}/action -- requires the server:manage scope
// (separate from server:provision/vps:provision). "start" accepts a service
// in either "stopped" or "suspended" status; everything else requires the
// specific prior status the action name implies (e.g. "stop" requires
// "running"). Confirmed directly against the real route, 2026-12-31 --
// this is what resource_vps.go's desired_state reconciliation calls when a
// plain `terraform apply` needs to bring an instance that stopped outside
// Terraform's knowledge (e.g. a guest-initiated poweroff) back to running,
// instead of the only prior option being a full destroy+recreate.
func (c *Client) ServiceAction(id int, action string) (string, error) {
	req := struct {
		Action string `json:"action"`
	}{Action: action}
	var resp struct {
		OK     bool   `json:"ok"`
		Status string `json:"status"`
	}
	if err := c.do("POST", "/api/v1/services/"+strconv.Itoa(id)+"/action", req, &resp); err != nil {
		return "", err
	}
	return resp.Status, nil
}
