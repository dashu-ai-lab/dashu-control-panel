// 表驱动复验按域隔离传输：重定向、握手／响应头超时、证书复用与不记录凭据。
package httpclient

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

const domainTestOrigin = "https://task.dashu-ai.yoodo.live"
const domainOtherOrigin = "https://catalog.dashu-ai.yoodo.live"
const domainTestEnvelope = `{"code":0,"message":"success","data":{}}`

// domainCA 由独立自签证书构造专用 CA 文本，不与客户端证书共用同一枚凭据。
func domainCA(t *testing.T, serial int64) []byte {
	t.Helper()
	_, leaf := taskPilotClientCertificate(t, serial)
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leaf.Raw})
}

// assertDomainFault 复验登记拒绝带 500002 码与描述，且不泄露证书或 CA 内容。
func assertDomainFault(t *testing.T, err error, secrets ...[]byte) {
	t.Helper()
	if err == nil {
		t.Fatal("跨域凭据复用或非法配置未被拒绝")
	}
	code, message, ok := specconst.CodeOf(err)
	if !ok || code != specconst.CodeManagedConfigError || message == "" ||
		!strings.Contains(err.Error(), "500002") {
		t.Fatal("异常缺少登记码或安全描述", err)
	}
	for _, secret := range secrets {
		if strings.Contains(err.Error(), string(secret)) ||
			strings.Contains(err.Error(), base64.StdEncoding.EncodeToString(secret)) {
			t.Fatal("错误正文泄露凭据", err)
		}
	}
}

// assertUpstreamTimeout 复验握手与响应头超时统一映射为 504001 带码错误。
func assertUpstreamTimeout(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, r.ErrUpstreamTimeout) {
		t.Fatalf("超时未映射为上游截止: %T %v", err, err)
	}
	code, message, ok := specconst.CodeOf(err)
	if !ok || code != specconst.CodeUpstreamTimeout || message == "" {
		t.Fatal("超时异常缺少登记码或描述", err)
	}
}

// TestDomainRegistryRejectsReusedCredentials 复验构造期按域隔离 CA／客户端证书。
func TestDomainRegistryRejectsReusedCredentials(t *testing.T) {
	first, _ := taskPilotClientCertificate(t, 101)
	second, _ := taskPilotClientCertificate(t, 102)
	firstCA, secondCA := domainCA(t, 201), domainCA(t, 202)
	base := DomainConfig{Name: "dashu-task", Origin: domainTestOrigin,
		CA: firstCA, Certificate: first}
	for _, tc := range []struct {
		name   string
		mutate func(*DomainConfig)
		accept bool
	}{
		{"不同域专用凭据", func(c *DomainConfig) {
			*c = DomainConfig{Name: "dashu-resource", Origin: domainOtherOrigin,
				CA: secondCA, Certificate: second}
		}, true},
		{"同名重复登记", func(*DomainConfig) {}, false},
		{"复用客户端证书", func(c *DomainConfig) {
			c.Name, c.Origin, c.CA = "dashu-resource", domainOtherOrigin, secondCA
		}, false},
		{"复用 CA", func(c *DomainConfig) {
			c.Name, c.Origin, c.Certificate = "dashu-resource", domainOtherOrigin, second
		}, false},
		{"缺客户端证书", func(c *DomainConfig) {
			c.Name, c.Certificate = "dashu-resource", tls.Certificate{}
		}, false},
		{"缺 CA", func(c *DomainConfig) {
			c.Name, c.CA = "dashu-resource", nil
		}, false},
		{"CA 不可解析", func(c *DomainConfig) {
			c.Name, c.CA = "dashu-resource", []byte("not-a-certificate")
		}, false},
		{"非 HTTPS 基址", func(c *DomainConfig) {
			c.Name, c.Origin = "dashu-resource", "http://catalog.example.invalid"
		}, false},
		{"基址带查询串", func(c *DomainConfig) {
			c.Name, c.Origin = "dashu-resource", domainOtherOrigin+"?env=test"
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry := NewDomainRegistry()
			if err := registry.Register(base); err != nil {
				t.Fatal(err)
			}
			cfg := base
			tc.mutate(&cfg)
			err := registry.Register(cfg)
			if tc.accept {
				if err != nil {
					t.Fatal("专用凭据被误拒", err)
				}
				if _, err := registry.Client(cfg.Name); err != nil {
					t.Fatal(err)
				}
				if len(registry.Names()) != 2 {
					t.Fatal("按域登记数不符", registry.Names())
				}
				return
			}
			assertDomainFault(t, err, firstCA, secondCA, first.Certificate[0], second.Certificate[0])
			if len(registry.Names()) != 1 {
				t.Fatal("被拒登记改变了域计数", registry.Names())
			}
		})
	}
}

// TestDomainClientEnforcesTransportIsolation 复验 TLS 1.3、超时与禁止重定向。
func TestDomainClientEnforcesTransportIsolation(t *testing.T) {
	cert, _ := taskPilotClientCertificate(t, 103)
	registry := NewDomainRegistry()
	if err := registry.Register(DomainConfig{Name: "dashu-task", Origin: domainTestOrigin,
		CA: domainCA(t, 203), Certificate: cert}); err != nil {
		t.Fatal(err)
	}
	hc, err := registry.Client("dashu-task")
	if err != nil {
		t.Fatal(err)
	}
	transport, ok := hc.Transport.(*http.Transport)
	if !ok {
		t.Fatal("按域客户端未使用专用传输")
	}
	cfg := transport.TLSClientConfig
	if cfg == nil || cfg.MinVersion != tls.VersionTLS13 || cfg.RootCAs == nil ||
		len(cfg.Certificates) != 1 || transport.TLSHandshakeTimeout <= 0 ||
		transport.ResponseHeaderTimeout <= 0 || hc.Timeout <= 0 {
		t.Fatal("按域传输隔离配置不全")
	}
	if err := hc.CheckRedirect(nil, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatal("按域客户端允许跟随重定向", err)
	}
	if _, err := registry.Client("unregistered"); err == nil {
		t.Fatal("未登记域返回了客户端")
	} else {
		assertDomainFault(t, err)
	}
}

// TestDomainRegistryDoesNotLogCredentials 静态复验登记层不输出证书或凭据。
func TestDomainRegistryDoesNotLogCredentials(t *testing.T) {
	raw, err := os.ReadFile("domain.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"log.", "fmt.Print", "t.Log", "slog.", "t.Errorf"} {
		if strings.Contains(string(raw), token) {
			t.Fatal("登记层含记录凭据的调用", token)
		}
	}
}

// TestRedirectsMapToBadResponseAndAreNotFollowed 复验 3xx 收敛 502001 且不跟随。
func TestRedirectsMapToBadResponseAndAreNotFollowed(t *testing.T) {
	contract := contractForTest(t)
	actor := r.Actor{ID: "employee", Scope: r.Scope{Tenant: "tenant", Environment: "test"}}
	followed := 0
	landing := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		followed++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(domainTestEnvelope))
	}))
	defer landing.Close()
	for _, status := range []int{301, 302, 307, 308} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			before := followed
			source := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
				w.Header().Set("Location", landing.URL+"/internal/v1/identity/me")
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(domainTestEnvelope))
			}))
			defer source.Close()
			client, err := New(Config{Contract: contract, Audience: "identity",
				Routes:      map[string]string{"getMe": source.URL + "/internal/v1/identity/me"},
				TokenSource: fixedToken("token"), Client: source.Client()})
			if err != nil {
				t.Fatal(err)
			}
			out, err := client.GetMe(context.Background(), actor, target.Request{})
			if !errors.Is(err, r.ErrUpstreamInvalidResponse) || out.Data != nil {
				t.Fatalf("重定向未按坏响应收敛: %T %v", err, err)
			}
			code, _, ok := specconst.CodeOf(err)
			if !ok || code != specconst.CodeUpstreamInvalidResponse {
				t.Fatal("重定向未映射 502001", err)
			}
			if followed != before {
				t.Fatal("客户端跟随了重定向", followed, before)
			}
		})
	}
}

// stalledListener 接受连接但不回 ServerHello，用于复验真实 TLS 握手超时。
type stalledListener struct {
	net.Listener
	mu     sync.Mutex
	conns  []net.Conn
	closed bool
}

func (l *stalledListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err == nil {
		l.mu.Lock()
		if l.closed {
			conn.Close()
		} else {
			l.conns = append(l.conns, conn)
		}
		l.mu.Unlock()
	}
	return conn, err
}

func (l *stalledListener) Close() error {
	err := l.Listener.Close()
	l.mu.Lock()
	l.closed = true
	for _, conn := range l.conns {
		conn.Close()
	}
	l.mu.Unlock()
	return err
}

// TestTransportTimeoutsMapToUpstreamDeadline 复验握手与响应头超时统一 504001。
func TestTransportTimeoutsMapToUpstreamDeadline(t *testing.T) {
	contract := contractForTest(t)
	actor := r.Actor{ID: "employee", Scope: r.Scope{Tenant: "tenant", Environment: "test"}}
	t.Run("响应头超时", func(t *testing.T) {
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
			time.Sleep(150 * time.Millisecond)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(domainTestEnvelope))
		}))
		defer server.Close()
		base, ok := server.Client().Transport.(*http.Transport)
		if !ok {
			t.Fatal("测试源站未提供 TLS 传输")
		}
		transport := base.Clone()
		transport.ResponseHeaderTimeout = 20 * time.Millisecond
		client, err := New(Config{Contract: contract, Audience: "identity",
			Routes:      map[string]string{"getMe": server.URL + "/internal/v1/identity/me"},
			TokenSource: fixedToken("token"), Client: &http.Client{Transport: transport}})
		if err != nil {
			t.Fatal(err)
		}
		_, err = client.GetMe(context.Background(), actor, target.Request{})
		assertUpstreamTimeout(t, err)
	})
	t.Run("TLS 握手超时", func(t *testing.T) {
		raw, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		listener := &stalledListener{Listener: raw}
		defer listener.Close()
		transport := &http.Transport{
			TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true},
			TLSHandshakeTimeout: 20 * time.Millisecond,
		}
		origin := "https://" + listener.Addr().String()
		client, err := New(Config{Contract: contract, Audience: "identity",
			Routes:      map[string]string{"getMe": origin + "/internal/v1/identity/me"},
			TokenSource: fixedToken("token"), Client: &http.Client{Transport: transport}})
		if err != nil {
			t.Fatal(err)
		}
		_, err = client.GetMe(context.Background(), actor, target.Request{})
		assertUpstreamTimeout(t, err)
	})
}
