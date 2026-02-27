package main

import (
	"embed"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"frameforge/internal/ffmpeg"
	"frameforge/internal/handler"
)

//go:embed web/*
var webFS embed.FS

func main() {
	// 1. Verify FFmpeg is available
	if err := ffmpeg.CheckInstalled(); err != nil {
		log.Fatalf("Dependency check failed: %v", err)
	}

	// 2. Create temp directory for thumbnails and uploads
	tempDir := filepath.Join(os.TempDir(), "frameforge")
	if err := os.MkdirAll(tempDir, 0o755); err != nil {
		log.Fatalf("Cannot create temp directory: %v", err)
	}
	defer os.RemoveAll(tempDir)

	// 3. Set up HTTP routes
	mux := http.NewServeMux()

	h := handler.New(tempDir)
	h.RegisterRoutes(mux)

	// Serve embedded web frontend
	webRoot, _ := fs.Sub(webFS, "web")
	fileServer := http.FileServer(http.FS(webRoot))
	mux.Handle("GET /", fileServer)

	// 4. Find an available port
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatalf("Cannot bind to port: %v", err)
	}
	addr := listener.Addr().String()

	// 5. Print URL for user to open manually
	url := "http://" + addr
	fmt.Println("======================================")
	fmt.Println("  FrameForge")
	fmt.Println("  Video to Image Sequence Converter")
	fmt.Println("======================================")
	fmt.Printf("  Running at: %s\n", url)
	fmt.Println("  Open this URL in your browser")
	fmt.Println("  Press Ctrl+C to stop")
	fmt.Println("======================================")

	// 6. Graceful shutdown
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		fmt.Println("\nShutting down...")
		listener.Close()
		os.Exit(0)
	}()

	// 7. Start serving with tuned timeouts
	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20, // 1 MB
	}
	if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Server error: %v", err)
	}
}

