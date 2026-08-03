// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package server

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gorilla/mux"
	"github.com/sebas/flag-edge/internal/audit"
	"github.com/sebas/flag-edge/internal/auth"
	"github.com/sebas/flag-edge/internal/metrics"
	"github.com/sebas/flag-edge/internal/rules"
	"github.com/sebas/flag-edge/internal/store"
	"github.com/sebas/flag-edge/internal/ws"
	"github.com/sebas/flag-edge/pkg/flag"
)

// TenantStore es opcional: si el store soporta tenants, se usa para /auth/token.
type TenantStore interface {
	GetTenantByAPIKey(apiKey string) (flag.Tenant, error)
}

// AuditStore es opcional: si el store soporta audit, se usa para registrar mutaciones.
type AuditStore interface {
	audit.Logger
	ListAudit(tenantID, flagKey string, limit int) []flag.AuditEntry
}

// Server representa el servidor HTTP de la API
type Server struct {
	router    *mux.Router
	store     store.Store
	wsHub     *ws.Hub
	sseSubMut sync.RWMutex
	sseSubs   map[chan flag.ConfigSnapshot]struct{}
	metrics   *metrics.Handler

	// V4: tenant + audit
	tenantStore TenantStore // nil si el store no soporta tenants
	auditStore  AuditStore  // nil si el store no soporta audit
	jwtEnabled  bool        // si true, endpoints protegidos usan JWT en vez de API key
}

// Option configura un Server en construcción (V4).
type Option func(*Server)

// WithTenantStore inyecta un store que soporta tenants (para /auth/token).
func WithTenantStore(ts TenantStore) Option {
	return func(s *Server) { s.tenantStore = ts }
}

// WithAuditStore inyecta un store que soporta audit log.
func WithAuditStore(as AuditStore) Option {
	return func(s *Server) { s.auditStore = as }
}

// WithJWTEnabled activa autenticación JWT en los endpoints protegidos.
func WithJWTEnabled() Option {
	return func(s *Server) { s.jwtEnabled = true }
}

// NewServer crea una nueva instancia del servidor (modo V3 compatible).
func NewServer(s store.Store, opts ...Option) *Server {
	// Create metrics store and handler
	metricsStore := metrics.NewStore()
	metricsHandler := metrics.NewHandler(metricsStore)

	srv := &Server{
		router:  mux.NewRouter(),
		store:   s,
		wsHub:   ws.NewHub(),
		sseSubs: make(map[chan flag.ConfigSnapshot]struct{}),
		metrics: metricsHandler,
	}

	for _, opt := range opts {
		opt(srv)
	}

	// Si hay auditStore nil, usar NoopLogger para que los Log* no paniqueen.
	// Start the WebSocket hub
	go srv.wsHub.Run()

	srv.routes()
	return srv
}

// routes registra todas las rutas de la API
func (s *Server) routes() {
	// Health check (público)
	s.router.HandleFunc("/health", s.health).Methods(http.MethodGet)

	// V4: Auth endpoint (POST /auth/token) — solo si el store soporta tenants
	if s.tenantStore != nil {
		s.router.HandleFunc("/auth/token", s.authToken).Methods(http.MethodPost)
	}

	// Flags lectura: pública para SDKs pero con JWT opcional para filtrar por tenant (V4)
	// GET /flags con JWT válido → lista solo flags del tenant del JWT
	// GET /flags sin JWT / inválido → lista todos (compatibilidad SDK)
	flagsGet := s.router.PathPrefix("").Subrouter()
	flagsGet.Use(auth.JWTOptionalMiddleware)
	flagsGet.HandleFunc("/flags", s.listFlagsTenant).Methods(http.MethodGet)
	flagsGet.HandleFunc("/flags/{key}", s.getFlagTenant).Methods(http.MethodGet)

	// V4: Audit log endpoint
	if s.auditStore != nil {
		auditRouter := s.router.PathPrefix("/audit").Subrouter()
		if s.jwtEnabled {
			auditRouter.Use(auth.JWTMiddleware)
		}
		auditRouter.HandleFunc("", s.listAudit).Methods(http.MethodGet)
		auditRouter.HandleFunc("/flags/{key}", s.listAuditForFlag).Methods(http.MethodGet)
	}

	// WebSocket endpoint for real-time flag updates (V5).
	// The server sends typed {type, payload} messages:
	//   - "snapshot" (full config on connect)
	//   - "update"   (incremental change broadcast after flag mutation)
	// Both /ws/flags (canonical) and /ws (legacy) are supported so
	// existing SDK clients keep working.
	serveWS := func(w http.ResponseWriter, r *http.Request) {
		ws.ServeWs(s.wsHub, s.store, w, r)
	}
	s.router.HandleFunc("/ws/flags", serveWS).Methods(http.MethodGet)
	s.router.HandleFunc("/ws", serveWS).Methods(http.MethodGet)

	// Config snapshot para SDKs (público para que SDKs polling lo consuman)
	s.router.HandleFunc("/config", s.getConfig).Methods(http.MethodGet)
	s.router.HandleFunc("/config/stream", s.streamConfig).Methods(http.MethodGet)

	// Metrics endpoints (V3) - dashboard y API de métricas
	s.metrics.RegisterRoutes(s.router)

	// Endpoints protegidos que requieren auth
	protected := s.router.PathPrefix("").Subrouter()
	if s.jwtEnabled {
		protected.Use(auth.JWTMiddleware)
	} else {
		protected.Use(auth.APIKeyMiddleware)
	}
	protected.HandleFunc("/flags", s.createFlag).Methods(http.MethodPost)
	protected.HandleFunc("/flags/{key}", s.updateFlag).Methods(http.MethodPut)
	protected.HandleFunc("/flags/{key}", s.deleteFlag).Methods(http.MethodDelete)
	protected.HandleFunc("/evaluate", s.evaluate).Methods(http.MethodPost)
}

// notifyChangeAfterMutation se ejecuta después de una mutación (create/update/delete)
// para notificar a todos los clientes conectados (SSE y WebSocket).
func (s *Server) notifyChangeAfterMutation() {
	flags := s.store.ListFlags()
	snapshot := flag.ConfigSnapshot{
		Flags:     flags,
		Generated: time.Now(),
	}

	// Notificar a clientes SSE
	s.sseSubMut.Lock()
	for ch := range s.sseSubs {
		select {
		case ch <- snapshot:
			// Enviado
		default:
			// Cliente lento, omitir
		}
	}
	s.sseSubMut.Unlock()

	// Notificar a clientes WebSocket
	s.wsHub.Notify(snapshot)
}

// health responde con OK
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

// listFlags responde con todos los flags (V1-V3, sin filtrar por tenant)
func (s *Server) listFlags(w http.ResponseWriter, r *http.Request) {
	flags := s.store.ListFlags()
	json.NewEncoder(w).Encode(flags)
}

// listFlagsTenant filtra flags por el tenant extraído del JWT (V4)
func (s *Server) listFlagsTenant(w http.ResponseWriter, r *http.Request) {
	tenantID := auth.TenantFromContext(r.Context())
	var flags []flag.Flag
	if tenantID != "" {
		flags = s.store.ListFlagsByTenant(tenantID)
	} else {
		flags = s.store.ListFlags()
	}
	json.NewEncoder(w).Encode(flags)
}

// getFlag responde con un flag especifico (V1-V3, sin filtrar por tenant)
func (s *Server) getFlag(w http.ResponseWriter, r *http.Request) {
	key := mux.Vars(r)["key"]

	f, err := s.store.GetFlag(key)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	json.NewEncoder(w).Encode(f)
}

// getFlagTenant obtiene un flag filtrando por tenant del JWT (V4)
func (s *Server) getFlagTenant(w http.ResponseWriter, r *http.Request) {
	key := mux.Vars(r)["key"]
	tenantID := auth.TenantFromContext(r.Context())

	var f flag.Flag
	var err error
	if tenantID != "" {
		f, err = s.store.GetFlagByTenantAndKey(tenantID, key)
	} else {
		f, err = s.store.GetFlag(key)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	json.NewEncoder(w).Encode(f)
}

// createFlag crea un nuevo flag (V4: asocia al tenant del JWT si jwtEnabled)
func (s *Server) createFlag(w http.ResponseWriter, r *http.Request) {
	var f flag.Flag

	if err := json.NewDecoder(r.Body).Decode(&f); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	if f.Key == "" {
		http.Error(w, "flag key is required", http.StatusBadRequest)
		return
	}

	if f.RolloutPercentage < 0 || f.RolloutPercentage > 100 {
		http.Error(w, "rollout percentage must be between 0 and 100", http.StatusBadRequest)
		return
	}

	// V4: si hay JWT, asociar el flag al tenant del context
	tenantID := ""
	user := "api-key"
	if s.jwtEnabled {
		tenantID = auth.TenantFromContext(r.Context())
		user = auth.SubjectFromContext(r.Context())
		f.TenantID = tenantID
	}

	if err := s.store.CreateFlag(f); err != nil {
		// V4: defender abstracciones como "already exists" frente a unique constraint y errores genéricos
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}

	// Audit log
	if s.auditStore != nil {
		audit.LogCreate(s.auditStore, tenantID, user, f.Key, &f)
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(f)
	go s.notifyChangeAfterMutation()
}

// updateFlag actualiza un flag existente (V4: respeta tenant)
func (s *Server) updateFlag(w http.ResponseWriter, r *http.Request) {
	key := mux.Vars(r)["key"]

	var f flag.Flag
	if err := json.NewDecoder(r.Body).Decode(&f); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	f.Key = key

	if f.RolloutPercentage < 0 || f.RolloutPercentage > 100 {
		http.Error(w, "rollout percentage must be between 0 and 100", http.StatusBadRequest)
		return
	}

	// V4: si hay JWT, obtener el flag original antes de update (para audit + tenant check)
	tenantID := ""
	user := "api-key"
	var oldFlag *flag.Flag
	if s.jwtEnabled {
		tenantID = auth.TenantFromContext(r.Context())
		user = auth.SubjectFromContext(r.Context())
		f.TenantID = tenantID
		if existing, err := s.store.GetFlagByTenantAndKey(tenantID, key); err == nil {
			oldFlag = &existing
			f.ID = existing.ID
			f.CreatedAt = existing.CreatedAt
		}
	}

	if err := s.store.UpdateFlag(f); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	// Audit log
	if s.auditStore != nil && oldFlag != nil {
		audit.LogUpdate(s.auditStore, tenantID, user, key, oldFlag, &f)
	}

	json.NewEncoder(w).Encode(f)
	go s.notifyChangeAfterMutation()
}

// deleteFlag elimina (soft delete) un flag existente (V4: respeta tenant)
func (s *Server) deleteFlag(w http.ResponseWriter, r *http.Request) {
	key := mux.Vars(r)["key"]

	// V4: obtener el flag antes de borrar (para audit)
	tenantID := ""
	user := "api-key"
	var oldFlag *flag.Flag
	if s.jwtEnabled {
		tenantID = auth.TenantFromContext(r.Context())
		user = auth.SubjectFromContext(r.Context())
		if existing, err := s.store.GetFlagByTenantAndKey(tenantID, key); err == nil {
			oldFlag = &existing
		}
	}

	// Borrar: si hay tenant specific store, usar DeleteFlagByTenant
	if sqliteStore, ok := s.store.(*store.SQLite); ok && tenantID != "" {
		if err := sqliteStore.DeleteFlagByTenant(tenantID, key); err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
	} else {
		if err := s.store.DeleteFlag(key); err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
	}

	// Audit log
	if s.auditStore != nil && oldFlag != nil {
		audit.LogDelete(s.auditStore, tenantID, user, key, oldFlag)
	}

	w.WriteHeader(http.StatusNoContent)
	go s.notifyChangeAfterMutation()
}

// authToken maneja POST /auth/token — genera un JWT si la API key es válida (V4)
func (s *Server) authToken(w http.ResponseWriter, r *http.Request) {
	if s.tenantStore == nil {
		http.Error(w, "auth not available", http.StatusNotImplemented)
		return
	}

	var req flag.AuthTokenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	if req.TenantID == "" || req.APIKey == "" {
		http.Error(w, "tenantId and apiKey are required", http.StatusBadRequest)
		return
	}

	// Verificar API key
	tenant, err := s.tenantStore.GetTenantByAPIKey(req.APIKey)
	if err != nil {
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		return
	}

	// Verificar que el tenant coincide
	if tenant.ID != req.TenantID {
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		return
	}

	// Generar token
	token, expiresAt, err := auth.GenerateToken(tenant.ID, 24*time.Hour)
	if err != nil {
		http.Error(w, "failed to generate token", http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(flag.AuthTokenResponse{
		Token:     token,
		ExpiresAt: expiresAt,
		TenantID:  tenant.ID,
	})
}

// listAudit maneja GET /audit — lista entradas de auditoría filtradas por tenant (V4)
func (s *Server) listAudit(w http.ResponseWriter, r *http.Request) {
	tenantID := auth.TenantFromContext(r.Context())
	limit := 100
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	entries := s.auditStore.ListAudit(tenantID, "", limit)
	json.NewEncoder(w).Encode(entries)
}

// listAuditForFlag maneja GET /audit/flags/{key} — audit log de un flag específico (V4)
func (s *Server) listAuditForFlag(w http.ResponseWriter, r *http.Request) {
	key := mux.Vars(r)["key"]
	tenantID := auth.TenantFromContext(r.Context())
	limit := 100
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	entries := s.auditStore.ListAudit(tenantID, key, limit)
	json.NewEncoder(w).Encode(entries)
}

// getConfig devuelve el snapshot compilado de configuración para los SDKs
func (s *Server) getConfig(w http.ResponseWriter, r *http.Request) {
	flags := s.store.ListFlags()

	snapshot := flag.ConfigSnapshot{
		Flags:     flags,
		Generated: time.Now(),
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-cache")
	json.NewEncoder(w).Encode(snapshot)
}

// streamConfig implementa Server-Sent Events para notificar cambios de configuración en tiempo real.
func (s *Server) streamConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch := make(chan flag.ConfigSnapshot, 1)
	s.sseSubMut.Lock()
	s.sseSubs[ch] = struct{}{}
	s.sseSubMut.Unlock()

	defer func() {
		s.sseSubMut.Lock()
		delete(s.sseSubs, ch)
		s.sseSubMut.Unlock()
		close(ch)
	}()

	// Enviar snapshot inicial
	flags := s.store.ListFlags()
	json.NewEncoder(w).Encode(flag.ConfigSnapshot{Flags: flags, Generated: time.Now()})
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}

	for {
		select {
		case snapshot := <-ch:
			json.NewEncoder(w).Encode(snapshot)
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
		case <-r.Context().Done():
			return
		}
	}
}

// evaluate evalua un flag para un usuario
func (s *Server) evaluate(w http.ResponseWriter, r *http.Request) {
	var req flag.EvaluationRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	if req.UserID == "" || req.FlagKey == "" {
		http.Error(w, "userId and flagKey are required", http.StatusBadRequest)
		return
	}

	// V4: si hay JWT, obtener el flag por tenant
	var f flag.Flag
	var err error
	if s.jwtEnabled {
		tenantID := auth.TenantFromContext(r.Context())
		if tenantID != "" {
			f, err = s.store.GetFlagByTenantAndKey(tenantID, req.FlagKey)
		} else {
			f, err = s.store.GetFlag(req.FlagKey)
		}
	} else {
		f, err = s.store.GetFlag(req.FlagKey)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	result := rules.Evaluate(f, req)
	json.NewEncoder(w).Encode(result)
}

// jsonError escribe un error JSON en la respuesta
func jsonError(w http.ResponseWriter, msg string, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// loggingMiddleware registra cada request
func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
		next.ServeHTTP(w, r)
	})
}

// Handler devuelve el router para usar con http.ListenAndServe
func (s *Server) Handler() http.Handler {
	return loggingMiddleware(s.router)
}
