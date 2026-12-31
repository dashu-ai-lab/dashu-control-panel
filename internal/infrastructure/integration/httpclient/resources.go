package httpclient

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
)

const resourceReadAudience = "resource-catalog-management"
const resourceReadCollection = "/internal/v1/panel/resources"

// NewManagedResourceReadPorts is limited to the isolated Governance listener.
// Use a dedicated client certificate and a pinned CA bundle, not workstation
// roots, proxy settings or the task transport.
func NewManagedResourceReadPorts(origin string, ca []byte, cert tls.Certificate, source ActorCredentialSource) (target.Ports, error) {
	u, err := url.Parse(origin)
	roots := x509.NewCertPool()
	if err != nil || origin != "https://"+u.Host || !isLoopback(u.Hostname()) ||
		len(cert.Certificate) == 0 || cert.PrivateKey == nil || !roots.AppendCertsFromPEM(ca) {
		return target.Ports{}, errors.New("managed resource reads require a loopback HTTPS Governance origin and dedicated mTLS configuration")
	}
	transport := &http.Transport{
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, Certificates: []tls.Certificate{cert}},
		TLSHandshakeTimeout: 2 * time.Second, ResponseHeaderTimeout: 5 * time.Second,
	}
	return newResourceReadPorts(origin+resourceReadCollection, source, &http.Client{Transport: transport, Timeout: 6 * time.Second})
}

// NewResourceReadPorts exposes only the two control-plane resource reads. The
// configured collection URL must serve the reviewed panel projection, not the
// legacy catalog registration model. The authority owns authorization, search,
// lane resolution and pagination; the BFF never reconstructs these from raw rows.
func NewResourceReadPorts(collectionURL string, source ActorCredentialSource) (target.Ports, error) {
	return newResourceReadPorts(collectionURL, source, nil)
}

func newResourceReadPorts(collectionURL string, source ActorCredentialSource, hc *http.Client) (target.Ports, error) {
	u, err := url.Parse(collectionURL)
	if err != nil || u.Scheme != "https" || u.Path == "" || strings.HasSuffix(u.Path, "/") ||
		strings.ContainsAny(collectionURL, "{}") || source == nil {
		return target.Ports{}, errors.New("resource reads require an explicit HTTPS collection URL and actor-bound credentials")
	}
	contract, err := target.Load()
	if err != nil {
		return target.Ports{}, err
	}
	client, err := newClient(Config{
		Contract: contract, Audience: resourceReadAudience, Client: hc, MaxBodyBytes: 1 << 20,
		Routes: map[string]string{
			"listResources": collectionURL,
			"getResource":   collectionURL + "/{resource_id}",
		},
	}, source)
	if err != nil {
		return target.Ports{}, err
	}
	return target.Ports{ListResources: client, GetResource: client}, nil
}

// Called only after response schema validation. These checks detect inconsistent
// projections but do not substitute for object authorization at the authority.
func validResourceRead(name string, q target.Request, data target.Object, header http.Header) bool {
	switch name {
	case "getResource":
		if data["id"] != q.Path["resource_id"] || !validResourceState(data) {
			return false
		}
		revisions := header.Values("X-Governance-Revision")
		if len(revisions) == 0 {
			return true
		}
		actions, _ := data["allowed_actions"].([]any)
		return len(revisions) == 1 && segment.MatchString(revisions[0]) &&
			(slices.Contains(actions, "resource.edit") || slices.Contains(actions, "resource.transfer"))
	case "listResources":
		items, ok := data["items"].([]any)
		if !ok || (q.Query["cursor"] != nil && q.Query["cursor"] == data["next_cursor"]) {
			return false
		}
		limit := float64(50)
		switch n := q.Query["limit"].(type) {
		case float64:
			limit = n
		case int:
			limit = float64(n)
		}
		if float64(len(items)) > limit {
			return false
		}
		seen := make(map[string]bool, len(items))
		for _, item := range items {
			row, _ := item.(target.Object)
			id, _ := row["id"].(string)
			if !safeSegment(id) || seen[id] || !validResourceState(row) {
				return false
			}
			seen[id] = true
			for _, key := range []string{"kind", "status", "access_state", "compatibility"} {
				if value, ok := q.Query[key].(string); ok && row[key] != value {
					return false
				}
			}
			if available, ok := q.Query["available"].(bool); ok && available != (row["access_state"] == "AVAILABLE") {
				return false
			}
		}
	}
	return true
}

func validResourceState(row target.Object) bool {
	return row["access_state"] != "AVAILABLE" || row["compatibility"] == "COMPATIBLE"
}
