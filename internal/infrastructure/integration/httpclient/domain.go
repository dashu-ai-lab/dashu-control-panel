// 按域隔离的 HTTPS 客户端登记：每个领域依赖独占 CA／客户端证书与传输策略，
// 构造期即拒绝跨域复用凭据，不记录证书、CA 或令牌内容。
package httpclient

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

// 隔离传输的超时上界在构造期固定，注入配置不能取消握手或响应头截止。
const (
	domainHandshakeTimeout = 2 * time.Second
	domainHeaderTimeout    = 10 * time.Second
	domainClientTimeout    = 15 * time.Second
)

// DomainConfig 是单一领域依赖的专用传输登记；凭据只做字节比对，不进日志或错误正文。
type DomainConfig struct {
	Name, Origin string
	CA           []byte
	Certificate  tls.Certificate
}

type domainState struct {
	ca   []byte
	cert []byte
	hc   *http.Client
}

// DomainRegistry 在装配期登记各域专用 HTTPS 客户端，拒绝跨域复用凭据。
type DomainRegistry struct {
	domains map[string]domainState
}

// NewDomainRegistry 返回空的按域登记表，不读取环境、不注入默认凭据。
func NewDomainRegistry() *DomainRegistry {
	return &DomainRegistry{domains: map[string]domainState{}}
}

// Register 校验域标识、HTTPS 基址、专用 CA／证书，且证书与 CA 不得跨域复用。
func (d *DomainRegistry) Register(cfg DomainConfig) error {
	if err := checkDomainConfig(cfg); err != nil {
		return err
	}
	if _, exists := d.domains[cfg.Name]; exists {
		return domainFault("领域依赖重复登记：" + cfg.Name)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(cfg.CA) {
		return domainFault("领域 CA 不可解析：" + cfg.Name)
	}
	leaf := cfg.Certificate.Certificate[0]
	for name, state := range d.domains {
		if bytes.Equal(state.cert, leaf) || bytes.Equal(state.ca, cfg.CA) {
			return domainFault("领域客户端证书或 CA 与 " + name + " 复用：" + cfg.Name)
		}
	}
	hc := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13,
				RootCAs: roots, Certificates: []tls.Certificate{cfg.Certificate}},
			TLSHandshakeTimeout:   domainHandshakeTimeout,
			ResponseHeaderTimeout: domainHeaderTimeout,
		},
		Timeout: domainClientTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	d.domains[cfg.Name] = domainState{ca: bytes.Clone(cfg.CA), cert: bytes.Clone(leaf), hc: hc}
	return nil
}

// checkDomainConfig 只做静态校验，不解析或输出凭据内容。
func checkDomainConfig(cfg DomainConfig) error {
	if cfg.Name == "" || len(cfg.Certificate.Certificate) == 0 ||
		cfg.Certificate.PrivateKey == nil || len(cfg.CA) == 0 {
		return domainFault("领域依赖缺少标识、CA 或客户端证书")
	}
	u, err := url.Parse(cfg.Origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" || cfg.Origin != "https://"+u.Host {
		return domainFault("领域依赖基址必须是规范 HTTPS 源：" + cfg.Name)
	}
	return nil
}

// Client 返回该域专用 HTTPS 客户端；未登记域返回带码托管配置错误。
func (d *DomainRegistry) Client(name string) (*http.Client, error) {
	state, ok := d.domains[name]
	if !ok {
		return nil, domainFault("领域依赖未登记：" + name)
	}
	return state.hc, nil
}

// Names 返回已登记域标识的排序副本，供装配分面复验，不暴露凭据。
func (d *DomainRegistry) Names() []string {
	names := make([]string, 0, len(d.domains))
	for name := range d.domains {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// domainFault 统一收敛为托管配置错误，同时带登记码、安全描述与可诊断原因链。
func domainFault(detail string) error {
	return specconst.Fail(specconst.CodeManagedConfigError,
		"托管配置错误："+detail, errors.New(detail))
}
