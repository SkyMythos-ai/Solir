package sandbox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"
)

// DomainApprovalFunc pauses an unknown outbound host request until the user grants ONCE/PROJECT or DENY.
type DomainApprovalFunc func(ctx context.Context, host, projectID string) (GrantScope, error)

// NetworkProxy is solird's embedded local HTTP/CONNECT proxy enforcing domain allowlists
// and live just-in-time approval capsules for sandboxed agent processes.
type NetworkProxy struct {
	policy    *PolicyStore
	approveFn DomainApprovalFunc
	listener  net.Listener
	server    *http.Server
	mu        sync.RWMutex
	projectID string
	onceHosts map[string]bool
	conns     map[net.Conn]struct{}
	wg        sync.WaitGroup
	port      int
}

// StartNetworkProxy binds a loopback-only proxy on 127.0.0.1:0.
func StartNetworkProxy(policy *PolicyStore, approveFn DomainApprovalFunc) (*NetworkProxy, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen network proxy: %w", err)
	}
	tcpAddr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		if closeErr := ln.Close(); closeErr != nil {
			slog.Debug("close non-tcp proxy listener", "err", closeErr)
		}
		return nil, errors.New("network proxy listener did not bind TCP address")
	}
	p := &NetworkProxy{
		policy:    policy,
		approveFn: approveFn,
		listener:  ln,
		onceHosts: make(map[string]bool),
		conns:     make(map[net.Conn]struct{}),
		port:      tcpAddr.Port,
	}
	p.server = &http.Server{
		Handler:           p,
		ReadHeaderTimeout: 10 * time.Second,
	}
	p.wg.Go(func() {
		if err := p.server.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Debug("network proxy serve ended", "err", err)
		}
	})
	return p, nil
}

// URL returns the loopback proxy URL injected into sandboxed child environments.
func (p *NetworkProxy) URL() string {
	return fmt.Sprintf("http://127.0.0.1:%d", p.port)
}

// Port returns the ephemeral loopback port bound by the proxy.
func (p *NetworkProxy) Port() int {
	return p.port
}

// SetActiveProject scopes project-level domain grants.
func (p *NetworkProxy) SetActiveProject(projectID string) {
	p.mu.Lock()
	p.projectID = projectID
	p.mu.Unlock()
}

// Close shuts down the local network proxy and drains all active tunnel goroutines.
func (p *NetworkProxy) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := p.server.Shutdown(ctx)
	p.closeTrackedConns()
	p.wg.Wait()
	return err
}

func (p *NetworkProxy) trackConn(c net.Conn) {
	p.mu.Lock()
	p.conns[c] = struct{}{}
	p.mu.Unlock()
}

func (p *NetworkProxy) untrackConn(c net.Conn) {
	p.mu.Lock()
	delete(p.conns, c)
	p.mu.Unlock()
}

func (p *NetworkProxy) closeTrackedConns() {
	p.mu.Lock()
	active := make([]net.Conn, 0, len(p.conns))
	for c := range p.conns {
		active = append(active, c)
	}
	p.conns = make(map[net.Conn]struct{})
	p.mu.Unlock()
	for _, c := range active {
		if err := c.Close(); err != nil {
			slog.Debug("close tracked proxy conn", "err", err)
		}
	}
}

func (p *NetworkProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := normalizeHost(r.Host)
	if !p.authorizeHost(r.Context(), host) {
		http.Error(w, fmt.Sprintf("solir sandbox blocked outbound host: %s", host), http.StatusForbidden)
		return
	}
	if r.Method == http.MethodConnect {
		p.handleConnect(w, r)
		return
	}
	p.handleHTTP(w, r)
}

func (p *NetworkProxy) authorizeHost(ctx context.Context, host string) bool {
	p.mu.RLock()
	projID := p.projectID
	onceOK := p.onceHosts[host]
	p.mu.RUnlock()
	if onceOK || p.policy.IsDomainAllowed(host, projID) {
		return true
	}
	if p.approveFn == nil {
		return false
	}
	scope, err := p.approveFn(ctx, host, projID)
	if err != nil || scope == ScopeDeny || scope == "" {
		return false
	}
	if scope == ScopeProject {
		if _, err := p.policy.AllowDomain(DomainRule{Host: host, Scope: ScopeProject, ProjectID: projID}); err != nil {
			slog.Debug("persist approved domain failed", "host", host, "err", err)
		}
		return true
	}
	p.mu.Lock()
	p.onceHosts[host] = true
	p.mu.Unlock()
	return true
}

func (p *NetworkProxy) handleConnect(w http.ResponseWriter, r *http.Request) {
	upstream, err := net.DialTimeout("tcp", r.Host, 10*time.Second)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		if closeErr := upstream.Close(); closeErr != nil {
			slog.Debug("close upstream conn", "err", closeErr)
		}
		http.Error(w, "hijack unsupported", http.StatusInternalServerError)
		return
	}
	clientConn, _, err := hj.Hijack()
	if err != nil {
		if closeErr := upstream.Close(); closeErr != nil {
			slog.Debug("close upstream conn", "err", closeErr)
		}
		return
	}
	if _, err := clientConn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
		if closeErr := clientConn.Close(); closeErr != nil {
			slog.Debug("close client conn after write error", "err", closeErr)
		}
		if closeErr := upstream.Close(); closeErr != nil {
			slog.Debug("close upstream conn after write error", "err", closeErr)
		}
		return
	}
	p.trackConn(clientConn)
	p.trackConn(upstream)
	p.wg.Add(2)
	go p.pipeAndClose(upstream, clientConn)
	go p.pipeAndClose(clientConn, upstream)
}

func (p *NetworkProxy) handleHTTP(w http.ResponseWriter, r *http.Request) {
	outReq := r.Clone(r.Context())
	outReq.RequestURI = ""
	resp, err := http.DefaultTransport.RoundTrip(outReq)
	if err != nil || resp == nil {
		msg := "upstream returned empty response"
		if err != nil {
			msg = err.Error()
		}
		http.Error(w, msg, http.StatusBadGateway)
		return
	}
	defer func() { _ = resp.Body.Close() }()
	for k, vals := range resp.Header {
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	if _, err := io.Copy(w, resp.Body); err != nil {
		slog.Debug("proxy response copy ended", "err", err)
	}
}

func (p *NetworkProxy) pipeAndClose(dst, src net.Conn) {
	defer p.wg.Done()
	defer p.untrackConn(dst)
	defer p.untrackConn(src)
	if _, err := io.Copy(dst, src); err != nil {
		slog.Debug("proxy tunnel copy ended", "err", err)
	}
	if err := dst.Close(); err != nil {
		slog.Debug("proxy tunnel close dst", "err", err)
	}
	if err := src.Close(); err != nil {
		slog.Debug("proxy tunnel close src", "err", err)
	}
}
