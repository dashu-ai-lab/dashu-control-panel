package httpapi

import (
	"bytes"
	"context"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// continuationWireProxy 在真正受理后切断首个 13 响应，并保留两次请求的比较证据。
// 该代理只编译进测试进程，不改变控制面默认路由、认证方式或生产端口。
type continuationWireProxy struct {
	next            http.Handler
	path, key       string
	mu              sync.Mutex
	posts, creates  int
	original        []byte
	receipt         []byte
	location        string
	dropped, replay bool
}

func (p *continuationWireProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost && r.URL.Path == "/api/v2/tasks" {
		p.mu.Lock()
		p.creates++
		p.mu.Unlock()
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if r.Method != http.MethodPost || r.URL.Path != p.path {
		p.next.ServeHTTP(w, r)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 128*1024+1))
	_ = r.Body.Close()
	if err != nil || len(raw) > 128*1024 || r.Header.Get("Idempotency-Key") != p.key {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	p.continueTask(w, r, raw)
}

// 只有完全相同的原键和报文字节才能到达第二次受理；其余路径不会制造通过证据。
func (p *continuationWireProxy) continueTask(w http.ResponseWriter, r *http.Request, raw []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.posts++
	if p.posts > 2 || (p.posts == 2 && !bytes.Equal(raw, p.original)) {
		w.WriteHeader(http.StatusConflict)
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	out := httptest.NewRecorder()
	p.next.ServeHTTP(out, r)
	if p.posts == 1 && out.Code == http.StatusAccepted && out.Header().Get("Location") != "" {
		p.original, p.receipt, p.location = raw, out.Body.Bytes(), out.Header().Get("Location")
		// HTTP/1.1 测试监听器提供劫持接口；在发送状态和响应头之前断开。
		conn, _, err := http.NewResponseController(w).Hijack()
		if err == nil {
			p.dropped = true
			_ = conn.Close()
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if p.posts == 2 {
		p.replay = p.dropped && out.Code == http.StatusAccepted &&
			p.location == out.Header().Get("Location") && bytes.Equal(p.receipt, out.Body.Bytes())
	}
	for name, values := range out.Header() {
		for _, value := range values {
			w.Header().Add(name, value)
		}
	}
	w.WriteHeader(out.Code)
	_, _ = w.Write(out.Body.Bytes())
}

// 桌面只信任本次回环 TLS 夹具；证书和临时钥匙串均未接入部署或用户配置。
func runDesktopContinuationWire(t *testing.T, h http.Handler, native, parent, key string) {
	t.Helper()
	if !filepath.IsAbs(native) || parent == "" || key == "" {
		t.Fatal("桌面续改夹具缺少可执行文件、父任务或原键")
	}
	p := &continuationWireProxy{next: h, path: "/api/v2/tasks/" + parent + "/continuations", key: key}
	srv := httptest.NewTLSServer(p)
	defer srv.Close()
	ca := filepath.Join(t.TempDir(), "loopback-ca.pem")
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	if err := os.WriteFile(ca, cert, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	node := os.Getenv("J1_DESKTOP_NODE_BIN")
	if node == "" {
		node = "node"
	} else if !filepath.IsAbs(node) {
		t.Fatal("指定桌面运行时时必须提供绝对路径")
	}
	cmd := exec.CommandContext(ctx, node, "node_modules/vitest/vitest.mjs", "run", "tests/continuationWire.test.ts")
	cmd.Dir = "../../../../../../dashu-desktop"
	cmd.Env = append(os.Environ(), "NODE_EXTRA_CA_CERTS="+ca, "J1_DESKTOP_WIRE_ORIGIN="+srv.URL,
		"J1_FIXTURE_PARENT="+parent, "J1_FIXTURE_KEY="+key)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("桌面续改断线联验失败: %v\n%s", err, out)
	}
	t.Log(string(out))
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.posts != 2 || p.creates != 0 || !p.dropped || !p.replay {
		t.Fatalf("未证明成功断线、原回执恢复及未误投 07: 续改=%d 建单=%d 断线=%v 恢复=%v",
			p.posts, p.creates, p.dropped, p.replay)
	}
}
