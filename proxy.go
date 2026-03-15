package main

import (
	"bufio"
	"fmt"
	"html"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"
)

type ProxyServer struct {
	store *RouteStore
}

func NewProxyServer(store *RouteStore) *ProxyServer {
	return &ProxyServer{store: store}
}

func (p *ProxyServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	// Extract subdomain from Host header
	host := r.Host
	if h := r.Header.Get("X-Forwarded-Host"); h != "" {
		host = h
	}

	// Remove port if present
	if idx := strings.LastIndex(host, ":"); idx != -1 {
		host = host[:idx]
	}

	// Extract first subdomain segment
	parts := strings.SplitN(host, ".", 2)
	subdomain := parts[0]

	route, ok := p.store.Get(subdomain)
	if !ok {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprintf(w, `<!DOCTYPE html><html><head><title>404 Not Found</title>
<style>body{font-family:system-ui;display:flex;align-items:center;justify-content:center;height:100vh;margin:0;background:#111;color:#eee}
.c{text-align:center}h1{font-size:4em;margin:0;color:#666}p{color:#888}</style></head>
<body><div class="c"><h1>404</h1><p>No route configured for <strong>%s</strong></p></div></body></html>`, html.EscapeString(subdomain))
		log.Printf("[PROXY] %s %s %s → 404 (no route) [%v]", r.Method, subdomain, r.URL.Path, time.Since(start))
		return
	}

	target := &url.URL{
		Scheme: "http",
		Host:   fmt.Sprintf("127.0.0.1:%d", route.Port),
	}

	proxy := httputil.NewSingleHostReverseProxy(target)

	// Disable response buffering for SSE support
	proxy.FlushInterval = -1

	// Custom transport with reasonable timeouts
	proxy.Transport = &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		ResponseHeaderTimeout: 0, // No timeout for SSE
	}

	// Set forwarding headers
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)

		// Determine client IP safely without blindly trusting incoming headers
		clientIP := r.RemoteAddr
		if host, _, err := net.SplitHostPort(clientIP); err == nil {
			clientIP = host
		}

		req.Header.Set("X-Real-IP", clientIP)
		
		fwd := r.Header.Get("X-Forwarded-For")
		if fwd == "" {
			req.Header.Set("X-Forwarded-For", clientIP)
		} else {
			req.Header.Set("X-Forwarded-For", fwd+", "+clientIP)
		}
		
		fwdHost := r.Header.Get("X-Forwarded-Host")
		if fwdHost == "" {
			fwdHost = r.Host
		}
		req.Header.Set("X-Forwarded-Host", fwdHost)
	}

	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Printf("[PROXY] %s %s → %d (backend error: %v) [%v]", r.Method, subdomain, http.StatusBadGateway, err, time.Since(start))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusBadGateway)
		fmt.Fprintf(w, `<!DOCTYPE html><html><head><title>502 Bad Gateway</title>
<style>body{font-family:system-ui;display:flex;align-items:center;justify-content:center;height:100vh;margin:0;background:#111;color:#eee}
.c{text-align:center}h1{font-size:4em;margin:0;color:#666}p{color:#888}</style></head>
<body><div class="c"><h1>502</h1><p>Backend for <strong>%s</strong> (port %d) is unreachable</p></div></body></html>`, html.EscapeString(subdomain), route.Port)
	}

	// Wrap response writer to capture status code for logging
	lw := &loggingResponseWriter{ResponseWriter: w, statusCode: 200}
	proxy.ServeHTTP(lw, r)

	log.Printf("[PROXY] %s %s %s → 127.0.0.1:%d → %d [%v]", r.Method, subdomain, r.URL.Path, route.Port, lw.statusCode, time.Since(start))
}

type loggingResponseWriter struct {
	http.ResponseWriter
	statusCode int
	hijacked   bool
}

func (lw *loggingResponseWriter) WriteHeader(code int) {
	lw.statusCode = code
	lw.ResponseWriter.WriteHeader(code)
}

func (lw *loggingResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if hj, ok := lw.ResponseWriter.(http.Hijacker); ok {
		lw.hijacked = true
		return hj.Hijack()
	}
	return nil, nil, fmt.Errorf("response writer does not support hijacking")
}

func (lw *loggingResponseWriter) Flush() {
	if f, ok := lw.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
