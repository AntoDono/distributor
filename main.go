package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

func main() {
	log.SetFlags(log.LstdFlags)

	// Load or create config (prompts for credentials on first run)
	cfg, err := LoadOrCreateConfig("config.json")
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// Load route store
	store, err := NewRouteStore("routes.json")
	if err != nil {
		log.Fatalf("Failed to load routes: %v", err)
	}

	// Session manager
	sessions := NewSessionManager()

	// Build proxy server (port 4000)
	proxy := NewProxyServer(store)
	proxyServer := &http.Server{
		Addr:    ":4000",
		Handler: proxy,
	}

	// Build admin server (port 4001)
	admin := NewAdminServer(store, cfg, sessions)
	adminServer := &http.Server{
		Addr:    ":4001",
		Handler: admin,
	}

	// Start both servers
	var wg sync.WaitGroup

	wg.Add(2)
	go func() {
		defer wg.Done()
		log.Printf("Reverse proxy listening on :4000")
		if err := proxyServer.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatalf("Proxy server error: %v", err)
		}
	}()

	go func() {
		defer wg.Done()
		log.Printf("Admin UI listening on :4001")
		if err := adminServer.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatalf("Admin server error: %v", err)
		}
	}()

	fmt.Println("Distributor is running. Press Ctrl+C to stop.")

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	proxyServer.Shutdown(ctx)
	adminServer.Shutdown(ctx)
	wg.Wait()
	log.Println("Stopped.")
}
