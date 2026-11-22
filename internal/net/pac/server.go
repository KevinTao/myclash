// Package pac 提供仅监听本机回环地址的 PAC HTTP 服务（ST-31）。
//
// 开启 PAC 时返回 200 并把脚本中的 %mixed-port% 替换为当前生效混合端口；
// 关闭 PAC 时同一端点返回 HTTP 503，避免系统缓存失效脚本。
package pac

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// PAC 端点与响应头常量。
const (
	EndpointPath = "/commands/pac"
	ContentType  = "application/x-ns-proxy-autoconfig; charset=utf-8"

	readHeaderTimeout = 5 * time.Second
)

// Server 管理仅监听 127.0.0.1 的本地 PAC HTTP 服务。
type Server struct {
	mu        sync.RWMutex
	enabled   bool
	script    string
	mixedPort int
	addr      string
	httpSrv   *http.Server
	ln        net.Listener
}

// New 创建未启动的 PAC 服务实例；可先用 Handler 进行无端口单测。
func New() *Server {
	return &Server{}
}

// Update 原子更新 PAC 启用状态、脚本正文与当前生效混合端口。
func (s *Server) Update(enabled bool, script string, mixedPort int) {
	s.mu.Lock()
	s.enabled = enabled
	s.script = script
	s.mixedPort = mixedPort
	s.mu.Unlock()
}

// SetMixedPort 在混合端口变化时仅刷新端口，不改变 PAC 开关与脚本正文。
func (s *Server) SetMixedPort(mixedPort int) {
	s.mu.Lock()
	s.mixedPort = mixedPort
	s.mu.Unlock()
}

// Enabled 返回当前 PAC 服务是否处于对外提供脚本的状态。
func (s *Server) Enabled() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.enabled
}

// URL 返回 PAC 端点完整地址；未启动时返回空字符串。
func (s *Server) URL() string {
	s.mu.RLock()
	addr := s.addr
	s.mu.RUnlock()
	if addr == "" {
		return ""
	}
	return "http://" + addr + EndpointPath
}

// Handler 返回可直接接入 httptest 或 http.Server 的处理器。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(EndpointPath, s.servePAC)
	return mux
}

// Start 在 127.0.0.1:<port> 启动监听（port 为 0 时由系统分配空闲端口）。
func (s *Server) Start(port int) error {
	s.mu.Lock()
	if s.ln != nil {
		s.mu.Unlock()
		return nil
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		s.mu.Unlock()
		return fmt.Errorf("监听本地 PAC 服务失败: %w", err)
	}
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
	}
	s.ln = ln
	s.httpSrv = srv
	s.addr = ln.Addr().String()
	s.mu.Unlock()

	go func() {
		if serveErr := srv.Serve(ln); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			_ = serveErr
		}
	}()
	return nil
}

// Close 优雅关闭本地 PAC HTTP 服务；重复调用安全。
func (s *Server) Close(ctx context.Context) error {
	s.mu.Lock()
	srv := s.httpSrv
	s.httpSrv = nil
	s.ln = nil
	s.addr = ""
	s.mu.Unlock()
	if srv == nil {
		return nil
	}
	return srv.Shutdown(ctx)
}

// servePAC 按当前启用态输出替换后的 PAC 脚本，或返回 503。
func (s *Server) servePAC(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.mu.RLock()
	enabled := s.enabled
	script := s.script
	port := s.mixedPort
	s.mu.RUnlock()

	if !enabled {
		http.Error(w, "pac disabled", http.StatusServiceUnavailable)
		return
	}
	body := RenderScript(script, port)
	w.Header().Set("Content-Type", ContentType)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = w.Write([]byte(body))
	}
}

// RenderScript 把脚本中的 %mixed-port% 替换为有效混合端口。
func RenderScript(script string, mixedPort int) string {
	if mixedPort <= 0 {
		mixedPort = 7897
	}
	return strings.ReplaceAll(script, "%mixed-port%", strconv.Itoa(mixedPort))
}
