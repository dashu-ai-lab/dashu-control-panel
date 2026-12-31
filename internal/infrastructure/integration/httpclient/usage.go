package httpclient

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

const usageAudience = "governance-metering-report"

var invocationUUID = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// NewManagedUsagePorts 只向独立报表来源发请求。运行时必须提供专用 CA、客户端证书和
// 将当前验证员工换取报表短期委托的权威；不接受通用服务令牌或任务 BFF 委托作为降级方案。
func NewManagedUsagePorts(origin string, ca []byte, cert tls.Certificate,
	source ActorCredentialSource) (target.Ports, error) {
	roots := x509.NewCertPool()
	if len(cert.Certificate) == 0 || cert.PrivateKey == nil || !roots.AppendCertsFromPEM(ca) {
		return target.Ports{}, errors.New("usage reports require dedicated mTLS trust and a client certificate")
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13,
		RootCAs: roots, Certificates: []tls.Certificate{cert}}, TLSHandshakeTimeout: 2 * time.Second,
		ResponseHeaderTimeout: 6 * time.Second}
	return newUsagePorts(origin, source, &http.Client{Transport: transport})
}

func newUsagePorts(origin string, source ActorCredentialSource, hc *http.Client) (target.Ports, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" || origin != "https://"+u.Host || source == nil || hc == nil {
		return target.Ports{}, errors.New("usage reports require HTTPS and employee delegation")
	}
	contract, err := target.Load()
	if err != nil {
		return target.Ports{}, err
	}
	prefix := origin + "/internal/v1/usage/"
	client, err := newClient(Config{
		Contract: contract, Audience: usageAudience, Client: hc, MaxBodyBytes: 512 << 10,
		Routes: map[string]string{
			"listEmployeeUsage": prefix + "employees",
			"getUsage":          prefix + "invocations/{invocation_id}",
		}}, source)
	if err != nil {
		return target.Ports{}, err
	}
	adapter := usageReports{client}
	return target.Ports{ListEmployeeUsage: adapter, GetUsage: adapter}, nil
}

type usageReports struct{ c *Client }

// 本地只校验边界、分页和响应关联，不缓存、不按员工拼页或自行汇总。
func (v usageReports) ListEmployeeUsage(ctx context.Context, a r.Actor, q target.Request) (target.Response, error) {
	from, fromOK := q.Query["from"].(string)
	to, toOK := q.Query["to"].(string)
	start, errStart := time.Parse(time.RFC3339Nano, from)
	end, errEnd := time.Parse(time.RFC3339Nano, to)
	if !fromOK || !toOK || errStart != nil || errEnd != nil ||
		!start.Before(end) || end.Sub(start) > 31*24*time.Hour {
		return target.Response{}, r.ErrInvalid
	}
	out, err := v.c.Call(ctx, a, "listEmployeeUsage", q)
	if err != nil {
		return target.Response{}, err
	}
	items, ok := taskPageItems(q, out.Data)
	var previous string
	for _, row := range items {
		item, _ := row.(target.Object)
		id, _ := item["employee_id"].(string)
		if id == "" || id <= previous || (q.Query["subject_ref"] != nil && q.Query["subject_ref"] != id) {
			return target.Response{}, r.ErrUpstreamInvalidResponse
		}
		previous = id
	}
	if !ok {
		return target.Response{}, r.ErrUpstreamInvalidResponse
	}
	return out, nil
}

// 明细只接受计量 UUID，并核对结果匹配请求对象以及已验证员工的环境。
func (v usageReports) GetUsage(ctx context.Context, a r.Actor, q target.Request) (target.Response, error) {
	id := q.Path["invocation_id"]
	if !invocationUUID.MatchString(id) {
		return target.Response{}, r.ErrInvalid
	}
	out, err := v.c.Call(ctx, a, "getUsage", q)
	if err != nil {
		return target.Response{}, err
	}
	if out.Data["invocation_id"] != id || out.Data["environment_ref"] != a.Scope.Environment {
		return target.Response{}, r.ErrUpstreamInvalidResponse
	}
	return out, nil
}

func usageReadOperation(name string) bool {
	return name == "getUsage" || name == "listEmployeeUsage"
}
