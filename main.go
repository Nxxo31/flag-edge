// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/sebas/flag-edge/internal/server"
	"github.com/sebas/flag-edge/internal/store"
)

var (
	addr = flag.String("addr", "localhost:8080", "Address to listen on")
)

func main() {
	flag.Parse()

	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.Printf("flag-edge starting on %s", *addr)

	s := store.NewMemory()
	srv := server.NewServer(s)

	httpServer := &http.Server{
		Addr:    *addr,
		Handler: srv.Handler(),
	}

	// Graceful shutdown
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		log.Println("shutting down...")
		httpServer.Close()
		os.Exit(0)
	}()

	fmt.Printf("flag-edge server running at http://%s\n", *addr)
	fmt.Println("endpoints:")
	fmt.Println("  GET    /health          - health check")
	fmt.Println("  GET    /flags           - list all flags")
	fmt.Println("  GET    /flags/{key}     - get flag by key")
	fmt.Println("  POST   /flags           - create flag")
	fmt.Println("  PUT    /flags/{key}     - update flag")
	fmt.Println("  DELETE /flags/{key}    - delete flag")
	fmt.Println("  GET    /config          - get config snapshot for SDKs")
	fmt.Println("  GET    /config/stream   - SSE streaming config (real-time updates)")
	fmt.Println("  POST   /evaluate        - evaluate flag for user")

	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}
