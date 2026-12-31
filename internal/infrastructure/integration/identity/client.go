package identity

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

const audience = "control-plane-api"
const path = "/internal/v1/identity/platform-session-verifications"

var tokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
var idPattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)

type Client struct {
	origin, tenant, environment string
	http                        *http.Client
}

// An independently enabled local TLS pilot; no redirects, proxy, demo or cache.
func New(origin, tenant, environment string, ca []byte, cert tls.Certificate) (*Client, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Host == "" || origin != "https://"+u.Host || net.ParseIP(u.Hostname()) == nil || !net.ParseIP(u.Hostname()).IsLoopback() || !idPattern.MatchString(tenant) || !idPattern.MatchString(environment) || len(cert.Certificate) == 0 || cert.PrivateKey == nil {
		return nil, errors.New("invalid identity pilot configuration")
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		return nil, errors.New("invalid identity service CA")
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: pool, Certificates: []tls.Certificate{cert}}, TLSHandshakeTimeout: 2 * time.Second, ResponseHeaderTimeout: 4 * time.Second}
	return &Client{origin: origin, tenant: tenant, environment: environment, http: &http.Client{Transport: transport, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (c *Client) Verify(q *http.Request) (r.VerifiedPrincipal, error) {
	var out r.VerifiedPrincipal
	auth := q.Header.Values("Authorization")
	if len(auth) == 0 {
		return out, r.ErrMissingCredential
	}
	if len(auth) != 1 {
		return out, r.ErrInvalidCredential
	}
	kind, token, ok := strings.Cut(auth[0], " ")
	if !ok || !strings.EqualFold(kind, "Bearer") || !tokenPattern.MatchString(token) {
		return out, r.ErrInvalidCredential
	}
	body, _ := json.Marshal(map[string]string{"access_token": token, "audience": audience})
	req, err := http.NewRequestWithContext(q.Context(), http.MethodPost, c.origin+path, bytes.NewReader(body))
	if err != nil {
		return out, r.ErrAuthorizationUnavailable
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return out, r.ErrAuthorizationUnavailable
	}
	defer resp.Body.Close()
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		return out, r.ErrAuthorizationUnavailable
	}
	var result struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    *struct {
			SessionID       string    `json:"session_id"`
			EmployeeID      string    `json:"employee_id"`
			TenantID        string    `json:"tenant_id"`
			EnvironmentRef  string    `json:"environment_ref"`
			Audience        string    `json:"audience"`
			AccessExpiresAt time.Time `json:"access_expires_at"`
		} `json:"data"`
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 65537))
	if err != nil || len(raw) > 65536 || json.Unmarshal(raw, &result) != nil {
		return out, r.ErrAuthorizationUnavailable
	}
	if resp.StatusCode == 401 && result.Data == nil {
		switch result.Code {
		case 401001:
			return out, r.ErrInvalidCredential
		case 401002:
			return out, r.ErrExpiredCredential
		}
	}
	if resp.StatusCode == 403 && result.Code == 403001 && result.Data == nil {
		return out, r.ErrForbidden
	}
	d := result.Data
	if resp.StatusCode != 200 || result.Code != 0 || result.Message != "success" || d == nil || !idPattern.MatchString(d.SessionID) || !idPattern.MatchString(d.EmployeeID) || d.TenantID != c.tenant || d.EnvironmentRef != c.environment || d.Audience != audience || !d.AccessExpiresAt.After(time.Now()) {
		return out, r.ErrAuthorizationUnavailable
	}
	return r.VerifiedPrincipal{EmployeeID: d.EmployeeID, TenantID: d.TenantID, EnvironmentRef: d.EnvironmentRef, ExpiresAt: d.AccessExpiresAt.UTC()}, nil
}
