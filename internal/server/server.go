// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package server

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/mux"
	"github.com/sebas/flag-edge/internal/auth"
	"github.com/sebas/flag-edge/internal/metrics"
	"github.com/sebas/flag-edge/internal/rules"
	"github.com/sebas/flag-edge/internal/store"
	"github.com/sebas/flag-edge/internal/ws"
	"github.com/sebas/flag-edge/pkg/flag"
)

// Server representa el servidor HTTP de la API
type Server struct {
	router    *mux.Router
	store     store.Store
	wsHub     *ws.Hub
	sseSubMut sync.RWMutex
	sseSubs   map[chan flag.ConfigSnapshot]struct{}
	metrics   *metrics.Handler
}

// NewServer crea una nueva instancia del servidor
func NewServer(s store.Store) *Server {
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

	// Start the WebSocket hub
	go srv.wsHub.Run()

	srv.routes()
	return srv
}

// routes registra todas las rutas de la API
func (s *Server) routes() {
	// Health check (público)
	s.router.HandleFunc("/health", s.health).Methods(http.MethodGet)

	// Flags lectura pública (para SDK polling)
	s.router.HandleFunc("/flags", s.listFlags).Methods(http.MethodGet)
	s.router.HandleFunc("/flags/{key}", s.getFlag).Methods(http.MethodGet)

	// WebSocket endpoint for real-time updates
	s.router.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		ws.ServeWs(s.wsHub, w, r)
	})

	// Config snapshot para SDKs (público para que SDKs polling lo consuman)
	s.router.HandleFunc("/config", s.getConfig).Methods(http.MethodGet)
	s.router.HandleFunc("/config/stream", s.streamConfig).Methods(http.MethodGet)

	// Metrics endpoints (V3) - dashboard y API de métricas
	s.metrics.RegisterRoutes(s.router)

	// Endpoints protegidos que requieren auth
	protected := s.router.PathPrefix("").Subrouter()
	protected.Use(auth.APIKeyMiddleware)
	protected.HandleFunc("/flags", s.createFlag).Methods(http.MethodPost)
	protected.HandleFunc("/flags/{key}", s.updateFlag).Methods(http.MethodPut)
	protected.HandleFunc("/flags/{key}", s.deleteFlag).Methods(http.MethodDelete)
	protected.HandleFunc("/evaluate", s.evaluate).Methods(http.MethodPost)
}

// notifyChangeAfterMutation se ejecuta después de una mutación (create/update/delete)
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

// listFlags responde con todos los flags
func (s *Server) listFlags(w http.ResponseWriter, r *http.Request) {
	flags := s.store.ListFlags()
	json.NewEncoder(w).Encode(flags)
}

// getFlag responde con un flag especifico
func (s *Server) getFlag(w http.ResponseWriter, r *http.Request) {
	key := mux.Vars(r)["key"]

	f, err := s.store.GetFlag(key)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	json.NewEncoder(w).Encode(f)
}

// createFlag crea un nuevo flag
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

	if err := s.store.CreateFlag(f); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(f)
	go s.notifyChangeAfterMutation()
}

// updateFlag actualiza un flag existente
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

	if err := s.store.UpdateFlag(f); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	json.NewEncoder(w).Encode(f)
	go s.notifyChangeAfterMutation()
}

// deleteFlag elimina un flag existente
func (s *Server) deleteFlag(w http.ResponseWriter, r *http.Request) {
	key := mux.Vars(r)["key"]

	if err := s.store.DeleteFlag(key); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusNoContent)
	go s.notifyChangeAfterMutation()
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

	f, err := s.store.GetFlag(req.FlagKey)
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
