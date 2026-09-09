// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package main

import (
	stdflag "flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/sebas/flag-edge/internal/server"
	"github.com/sebas/flag-edge/internal/store"
	flagtypes "github.com/sebas/flag-edge/pkg/flag"
)

var (
	addr      = stdflag.String("addr", "localhost:8080", "Address to listen on")
	storeType = stdflag.String("store", "memory", "Store type: 'memory' or 'sqlite'")
	dbPath    = stdflag.String("db", "flag-edge.db", "SQLite database path (when --store=sqlite)")
	jwtAuth   = stdflag.Bool("jwt", false, "Enable JWT authentication (V4 multi-tenancy)")
	seedData  = stdflag.Bool("seed", false, "Seed a default tenant and demo flag for testing")
)

func main() {
	stdflag.Parse()

	log.SetFlags(log.LstdFlags | log.Lshortfile)

	var (
		s          store.Store
		tenantSrv  server.TenantStore
		auditStore server.AuditStore
	)

	// Configurar store según el tipo
	switch *storeType {
	case "sqlite":
		sqliteStore, err := store.NewSQLite(*dbPath)
		if err != nil {
			log.Fatalf("failed to open sqlite: %v", err)
		}
		defer sqliteStore.Close()
		s = sqliteStore
		tenantSrv = sqliteStore
		auditStore = sqliteStore
		log.Printf("using SQLite store: %s", *dbPath)
	case "memory":
		s = store.NewMemory()
		log.Println("using in-memory store (data will NOT persist)")
	default:
		log.Fatalf("unknown store type: %s (use 'memory' or 'sqlite')", *storeType)
	}

	// Opciones del server
	opts := []server.Option{}
	if *jwtAuth {
		opts = append(opts, server.WithJWTEnabled())
		if tenantSrv != nil {
			opts = append(opts, server.WithTenantStore(tenantSrv))
		} else {
			log.Println("WARNING: JWT enabled but store does not support tenants; /auth/token will be disabled")
		}
		if auditStore != nil {
			opts = append(opts, server.WithAuditStore(auditStore))
		}
	}

	// Seed datos demo si se solicita y estamos en SQLite
	if *seedData {
		if *storeType != "sqlite" {
			log.Println("WARNING: --seed only works with --store=sqlite; skipping")
		} else {
			seedDemoData(sqliteStoreGet(s))
		}
	}

	srv := server.NewServer(s, opts...)
	log.Printf("flag-edge starting on %s (store=%s, jwt=%v)", *addr, *storeType, *jwtAuth)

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
	fmt.Println("  GET    /health              - health check")
	fmt.Println("  GET    /flags               - list all flags")
	fmt.Println("  GET    /flags/{key}         - get flag by key")
	fmt.Println("  POST   /flags               - create flag (auth required)")
	fmt.Println("  PUT    /flags/{key}         - update flag (auth required)")
	fmt.Println("  DELETE /flags/{key}         - delete flag (auth required)")
	fmt.Println("  GET    /config              - get config snapshot for SDKs")
	fmt.Println("  GET    /config/stream       - SSE streaming config (real-time updates)")
	fmt.Println("  GET    /ws/flags            - WebSocket streaming (V5 real-time, bidirectional)")
	fmt.Println("  GET    /ws                  - WebSocket streaming (legacy alias)")
	fmt.Println("  POST   /evaluate            - evaluate flag for user")
	fmt.Println("  --- Metrics Dashboard (V3) ---")
	fmt.Println("  GET    /metrics/dashboard   - A/B metrics dashboard (HTML)")
	fmt.Println("  POST   /metrics/events      - record exposure/conversion event")
	fmt.Println("  GET    /metrics/summary     - all metric summaries")
	fmt.Println("  --- V4: Auth & Multi-tenancy ---")
	if *jwtAuth {
		fmt.Println("  POST   /auth/token          - generate JWT (tenantId + apiKey)")
		fmt.Println("  GET    /audit               - audit log (JWT required)")
		fmt.Println("  GET    /audit/flags/{key}   - audit log for a flag (JWT required)")
	} else {
		fmt.Println("  (JWT auth disabled — use --jwt to enable multi-tenancy)")
	}

	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}

// sqliteStoreGet hace type assertion para acceder al store concreto.
func sqliteStoreGet(s store.Store) *store.SQLite {
	if ss, ok := s.(*store.SQLite); ok {
		return ss
	}
	return nil
}

// seedDemoData crea un tenant por defecto y un flag de demostración.
func seedDemoData(db *store.SQLite) {
	if db == nil {
		return
	}
	// Crear tenant por defecto si no existe
	tenants := db.ListTenants()
	if len(tenants) == 0 {
		_ = db.CreateTenant(flagtypes.Tenant{
			ID:     "default",
			Name:   "Default Tenant",
			APIKey: "dev-key-flag-edge-2026",
		})
		log.Println("seeded default tenant (id=default, apiKey=dev-key-flag-edge-2026)")
	}
}
