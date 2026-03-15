package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed static/*
var staticFiles embed.FS

var nameRegex = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
var loginMu sync.Mutex

type AdminServer struct {
	store    *RouteStore
	config   *Config
	sessions *SessionManager
	mux      *http.ServeMux
}

func NewAdminServer(store *RouteStore, config *Config, sessions *SessionManager) *AdminServer {
	a := &AdminServer{
		store:    store,
		config:   config,
		sessions: sessions,
		mux:      http.NewServeMux(),
	}
	a.setupRoutes()
	return a
}

func (a *AdminServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mux.ServeHTTP(w, r)
}

func (a *AdminServer) setupRoutes() {
	// API routes
	a.mux.HandleFunc("/api/login", a.handleLogin)
	a.mux.HandleFunc("/api/logout", a.requireAuth(a.handleLogout))
	a.mux.HandleFunc("/api/me", a.requireAuth(a.handleMe))
	a.mux.HandleFunc("/api/routes", a.requireAuth(a.handleRoutes))
	a.mux.HandleFunc("/api/routes/", a.requireAuth(a.handleRouteByName))
	a.mux.HandleFunc("/api/health", a.requireAuth(a.handleHealthAll))
	a.mux.HandleFunc("/api/health/", a.requireAuth(a.handleHealthByName))

	// Static files & pages
	staticFS, _ := fs.Sub(staticFiles, "static")
	fileServer := http.FileServer(http.FS(staticFS))

	a.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// Login page is accessible without auth — serve login.html at /login
		if r.URL.Path == "/login" || r.URL.Path == "/login.html" {
			r.URL.Path = "/login.html"
			fileServer.ServeHTTP(w, r)
			return
		}

		// Check for static assets (css, js files) — serve without auth redirect
		if strings.HasSuffix(r.URL.Path, ".css") || strings.HasSuffix(r.URL.Path, ".js") || strings.HasSuffix(r.URL.Path, ".ico") {
			fileServer.ServeHTTP(w, r)
			return
		}

		// All other pages need auth
		cookie, err := r.Cookie("session")
		if err != nil || cookie.Value == "" {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		if _, ok := a.sessions.Get(cookie.Value); !ok {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}

		// Serve index.html for the dashboard
		fileServer.ServeHTTP(w, r)
	})
}

func (a *AdminServer) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("session")
		if err != nil || cookie.Value == "" {
			jsonError(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if _, ok := a.sessions.Get(cookie.Value); !ok {
			jsonError(w, "session expired", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (a *AdminServer) handleLogin(w http.ResponseWriter, r *http.Request) {
	loginMu.Lock()
	defer loginMu.Unlock()
	
	if r.Method != http.MethodPost {
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid request body", http.StatusBadRequest)
		return
	}

	if req.Username != a.config.Username || !a.config.CheckPassword(req.Password) {
		jsonError(w, "invalid credentials", http.StatusUnauthorized)
		return
	}

	token, err := a.sessions.Create(req.Username)
	if err != nil {
		jsonError(w, "failed to create session", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(sessionTTL.Seconds()),
	})

	jsonResponse(w, map[string]string{"status": "ok"})
}

func (a *AdminServer) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	cookie, _ := r.Cookie("session")
	if cookie != nil {
		a.sessions.Delete(cookie.Value)
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil,
		MaxAge:   -1,
	})

	jsonResponse(w, map[string]string{"status": "ok"})
}

func (a *AdminServer) handleMe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	jsonResponse(w, map[string]string{"username": a.config.Username})
}

func (a *AdminServer) handleRoutes(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		routes := a.store.GetAll()
		jsonResponse(w, routes)

	case http.MethodPost:
		var req struct {
			Name        string `json:"name"`
			Port        int    `json:"port"`
			Description string `json:"description"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonError(w, "invalid request body", http.StatusBadRequest)
			return
		}

		if err := validateRoute(req.Name, req.Port); err != nil {
			jsonError(w, err.Error(), http.StatusBadRequest)
			return
		}

		route := Route{Port: req.Port, Description: req.Description}
		if err := a.store.Add(req.Name, route); err != nil {
			jsonError(w, err.Error(), http.StatusConflict)
			return
		}

		log.Printf("[ADMIN] Route added: %s → port %d", req.Name, req.Port)
		jsonResponse(w, map[string]string{"status": "ok"})

	default:
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *AdminServer) handleRouteByName(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/api/routes/")
	if name == "" {
		jsonError(w, "name required", http.StatusBadRequest)
		return
	}

	switch r.Method {
	case http.MethodPut:
		var req struct {
			Port        int    `json:"port"`
			Description string `json:"description"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonError(w, "invalid request body", http.StatusBadRequest)
			return
		}

		if err := validateRoute(name, req.Port); err != nil {
			jsonError(w, err.Error(), http.StatusBadRequest)
			return
		}

		route := Route{Port: req.Port, Description: req.Description}
		if err := a.store.Update(name, route); err != nil {
			jsonError(w, err.Error(), http.StatusNotFound)
			return
		}

		log.Printf("[ADMIN] Route updated: %s → port %d", name, req.Port)
		jsonResponse(w, map[string]string{"status": "ok"})

	case http.MethodDelete:
		if err := a.store.Delete(name); err != nil {
			jsonError(w, err.Error(), http.StatusNotFound)
			return
		}

		log.Printf("[ADMIN] Route deleted: %s", name)
		jsonResponse(w, map[string]string{"status": "ok"})

	default:
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *AdminServer) handleHealthAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	routes := a.store.GetAll()
	result := make(map[string]map[string]interface{})

	var wg sync.WaitGroup
	var mu sync.Mutex

	for name, route := range routes {
		wg.Add(1)
		go func(n string, rt Route) {
			defer wg.Done()
			healthy := checkPort(rt.Port)
			mu.Lock()
			result[n] = map[string]interface{}{
				"port":        rt.Port,
				"description": rt.Description,
				"healthy":     healthy,
			}
			mu.Unlock()
		}(name, route)
	}

	wg.Wait()
	jsonResponse(w, result)
}

func (a *AdminServer) handleHealthByName(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	name := strings.TrimPrefix(r.URL.Path, "/api/health/")
	if name == "" {
		jsonError(w, "name required", http.StatusBadRequest)
		return
	}

	route, ok := a.store.Get(name)
	if !ok {
		jsonError(w, "route not found", http.StatusNotFound)
		return
	}

	healthy := checkPort(route.Port)
	jsonResponse(w, map[string]interface{}{
		"name":        name,
		"port":        route.Port,
		"description": route.Description,
		"healthy":     healthy,
	})
}

func checkPort(port int) bool {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 2*time.Second)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func validateRoute(name string, port int) error {
	if !nameRegex.MatchString(name) {
		return fmt.Errorf("name must be lowercase alphanumeric with hyphens, 1-63 chars (got: '%s')", name)
	}
	if port < 1024 || port > 65535 {
		return fmt.Errorf("port must be between 1024 and 65535 (got: %s)", strconv.Itoa(port))
	}
	return nil
}

func jsonResponse(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

func jsonError(w http.ResponseWriter, msg string, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
