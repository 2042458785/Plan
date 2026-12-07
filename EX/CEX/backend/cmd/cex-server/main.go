package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ddy/cex-backend/internal/api"
)

func main() {
	addr := flag.String("addr", ":8090", "HTTP/WS listen address")
	staticDir := flag.String("static", "", "Optional frontend dist directory to serve")
	statePath := flag.String("state", "data/cex_state.json", "Persistent state snapshot file")
	flag.Parse()

	if envAddr := os.Getenv("CEX_ADDR"); envAddr != "" {
		*addr = envAddr
	}
	if envStatic := os.Getenv("CEX_STATIC_DIR"); envStatic != "" {
		*staticDir = envStatic
	}

	srv := api.NewServerWithStore(*staticDir, *statePath)
	srv.Start()
	defer srv.Stop()

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("🚀 OKX-Grade CEX Core Engine listening on http://localhost%s (WS: ws://localhost%s/ws/v5/public)", *addr, *addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	log.Println("Shutting down CEX Core Engine gracefully...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}
