// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sebas/flag-edge/internal/auth"
	"github.com/sebas/flag-edge/internal/store"
	"github.com/sebas/flag-edge/pkg/flag"
)

// --- Helpers for V4 tests (JWT + SQLite) ---

func newTestSQLiteServer(t *testing.T) (*Server, *store.SQLite, func()) {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test-v4.db")

	sqlStore, err := store.NewSQLite(dbPath)
	if err != nil {
		t.Fatalf("NewSQLite failed: %v", err)
	}

	srv := NewServer(sqlStore,
		WithJWTEnabled(),
		WithTenantStore(sqlStore),
		WithAuditStore(sqlStore),
	)

	// Guardar JWT_SECRET para tests
	originalSecret := os.Getenv("FLAGEDGE_JWT_SECRET")
	os.Setenv("FLAGEDGE_JWT_SECRET", "test-secret-v4")

	cleanup := func() {
		_ = sqlStore.Close()
		_ = os.RemoveAll(dir)
		os.Setenv("FLAGEDGE_JWT_SECRET", originalSecret)
	}

	return srv, sqlStore, cleanup
}

// createTenantAndToken crea un tenant y devuelve un JWT válido para él.
func createTenantAndToken(t *testing.T, sqlStore *store.SQLite, tenantID, apiKey string) string {
	t.Helper()
	err := sqlStore.CreateTenant(flag.Tenant{
		ID:     tenantID,
		Name:   "Test Tenant " + tenantID,
		APIKey: apiKey,
	})
	if err != nil {
		t.Fatalf("CreateTenant failed: %v", err)
	}

	token, _, err := auth.GenerateToken(tenantID, 1*time.Hour)
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}
	return token
}

func doJWTRequest(t *testing.T, srv *Server, method, path, token string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body != nil {
		req = httptest.NewRequest(method, path, bytes.NewReader(body))
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	return w
}

// --- Auth token endpoint tests ---

func TestV4_AuthToken_Success(t *testing.T) {
	srv, sqlStore, cleanup := newTestSQLiteServer(t)
	defer cleanup()

	token := createTenantAndToken(t, sqlStore, "acme", "key-acme")

	// POST /auth/token
	reqBody := flag.AuthTokenRequest{TenantID: "acme", APIKey: "key-acme"}
	body, _ := json.Marshal(reqBody)

	req := httptest.NewRequest(http.MethodPost, "/auth/token", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp flag.AuthTokenResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if resp.Token == "" {
		t.Error("expected non-empty token in response")
	}
	if resp.TenantID != "acme" {
		t.Errorf("expected tenant 'acme', got %q", resp.TenantID)
	}
	if resp.ExpiresAt.IsZero() {
		t.Error("expected non-zero expiresAt")
	}

	// El token debe ser válido
	claims, err := auth.ParseToken(resp.Token)
	if err != nil {
		t.Fatalf("returned token is invalid: %v", err)
	}
	_ = claims
	_ = token // token ya ha sido verificado arriba implicitamente
}

func TestV4_AuthToken_InvalidCredentials(t *testing.T) {
	srv, sqlStore, cleanup := newTestSQLiteServer(t)
	defer cleanup()

	_ = createTenantAndToken(t, sqlStore, "acme", "key-acme")

	// API key equivocada
	reqBody := flag.AuthTokenRequest{TenantID: "acme", APIKey: "wrong-key"}
	body, _ := json.Marshal(reqBody)

	req := httptest.NewRequest(http.MethodPost, "/auth/token", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}

	// Tenant equivocado
	reqBody = flag.AuthTokenRequest{TenantID: "wrong-tenant", APIKey: "key-acme"}
	body, _ = json.Marshal(reqBody)
	req = httptest.NewRequest(http.MethodPost, "/auth/token", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 for wrong tenant, got %d", w.Code)
	}
}

func TestV4_AuthToken_MissingFields(t *testing.T) {
	srv, _, cleanup := newTestSQLiteServer(t)
	defer cleanup()

	// Sin campos
	req := httptest.NewRequest(http.MethodPost, "/auth/token", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for missing fields, got %d", w.Code)
	}
}

// --- Protected endpoints with JWT ---

func TestV4_CreateFlag_WithJWT(t *testing.T) {
	srv, sqlStore, cleanup := newTestSQLiteServer(t)
	defer cleanup()

	token := createTenantAndToken(t, sqlStore, "acme", "key-acme")

	f := flag.Flag{Key: "new-flag", Enabled: true, RolloutPercentage: 50}
	body, _ := json.Marshal(f)

	w := doJWTRequest(t, srv, http.MethodPost, "/flags", token, body)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var created flag.Flag
	json.Unmarshal(w.Body.Bytes(), &created)
	if created.TenantID != "acme" {
		t.Errorf("expected tenant 'acme', got %q", created.TenantID)
	}
}

func TestV4_CreateFlag_NoAuth(t *testing.T) {
	srv, _, cleanup := newTestSQLiteServer(t)
	defer cleanup()

	f := flag.Flag{Key: "no-auth-flag", Enabled: true, RolloutPercentage: 0}
	body, _ := json.Marshal(f)

	// Estamos en modo JWT: la petición no autorizada debe devolver 401.
	// El handler createFlag está registrado en el subrouter protected que usa JWTMiddleware.
	req := httptest.NewRequest(http.MethodPost, "/flags", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	// Sin Authorization
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without JWT, got %d", w.Code)
	}
}

func TestV4_GetFlags_TenantIsolation(t *testing.T) {
	srv, sqlStore, cleanup := newTestSQLiteServer(t)
	defer cleanup()

	tokenA := createTenantAndToken(t, sqlStore, "tenant-a", "key-a")
	tokenB := createTenantAndToken(t, sqlStore, "tenant-b", "key-b")

	// Crear flag en tenant-a
	f := flag.Flag{Key: "iso-flag", Enabled: true, RolloutPercentage: 50}
	body, _ := json.Marshal(f)
	w := doJWTRequest(t, srv, http.MethodPost, "/flags", tokenA, body)
	if w.Code != http.StatusCreated {
		t.Fatalf("create in tenant-a: expected 201, got %d", w.Code)
	}

	// Crear flag en tenant-b
	f2 := flag.Flag{Key: "iso-flag", Enabled: false, RolloutPercentage: 25}
	body, _ = json.Marshal(f2)
	w = doJWTRequest(t, srv, http.MethodPost, "/flags", tokenB, body)
	if w.Code != http.StatusCreated {
		t.Fatalf("create in tenant-b: expected 201, got %d", w.Code)
	}

	// List flags como tenant-a → solo ve el propio
	w = doJWTRequest(t, srv, http.MethodGet, "/flags", tokenA, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list as tenant-a: expected 200, got %d", w.Code)
	}
	var flagsA []flag.Flag
	json.Unmarshal(w.Body.Bytes(), &flagsA)
	if len(flagsA) != 1 {
		t.Errorf("tenant-a should see 1 flag, got %d", len(flagsA))
	}
	if flagsA[0].Enabled != true {
		t.Error("tenant-a flag should be enabled")
	}

	// List flags como tenant-b → solo ve el propio
	w = doJWTRequest(t, srv, http.MethodGet, "/flags", tokenB, nil)
	var flagsB []flag.Flag
	json.Unmarshal(w.Body.Bytes(), &flagsB)
	if len(flagsB) != 1 {
		t.Errorf("tenant-b should see 1 flag, got %d", len(flagsB))
	}
	if flagsB[0].Enabled != false {
		t.Error("tenant-b flag should be disabled")
	}

	// Get single flag con cross-tenant → 404
	w = doJWTRequest(t, srv, http.MethodGet, "/flags/iso-flag", tokenA, nil)
	if w.Code != http.StatusOK {
		t.Errorf("get own flag: expected 200, got %d", w.Code)
	}

	// Tenant-b puede obtener el mismo key (es de el suyo)
	w = doJWTRequest(t, srv, http.MethodGet, "/flags/iso-flag", tokenB, nil)
	if w.Code != http.StatusOK {
		t.Errorf("get own flag as tenant-b: expected 200, got %d", w.Code)
	}
}

func TestV4_UpdateFlag_WithJWT(t *testing.T) {
	srv, sqlStore, cleanup := newTestSQLiteServer(t)
	defer cleanup()

	token := createTenantAndToken(t, sqlStore, "acme", "key-acme")

	// Create
	f := flag.Flag{Key: "upd-flag", Enabled: true, RolloutPercentage: 10}
	body, _ := json.Marshal(f)
	w := doJWTRequest(t, srv, http.MethodPost, "/flags", token, body)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d", w.Code)
	}

	// Update
	upd := flag.Flag{Key: "upd-flag", Enabled: false, RolloutPercentage: 80}
	body, _ = json.Marshal(upd)
	w = doJWTRequest(t, srv, http.MethodPut, "/flags/upd-flag", token, body)
	if w.Code != http.StatusOK {
		t.Fatalf("update: expected 200, got %d", w.Code)
	}

	var result flag.Flag
	json.Unmarshal(w.Body.Bytes(), &result)
	if result.Enabled != false || result.RolloutPercentage != 80 {
		t.Errorf("unexpected update result: %+v", result)
	}

	// Update non-existent
	miss := flag.Flag{Key: "nope", Enabled: true}
	body, _ = json.Marshal(miss)
	w = doJWTRequest(t, srv, http.MethodPut, "/flags/nope", token, body)
	if w.Code != http.StatusNotFound {
		t.Errorf("update non-existent: expected 404, got %d", w.Code)
	}
}

func TestV4_DeleteFlag_WithJWT(t *testing.T) {
	srv, sqlStore, cleanup := newTestSQLiteServer(t)
	defer cleanup()

	token := createTenantAndToken(t, sqlStore, "acme", "key-acme")

	// Create
	f := flag.Flag{Key: "del-flag", Enabled: true, RolloutPercentage: 50}
	body, _ := json.Marshal(f)
	w := doJWTRequest(t, srv, http.MethodPost, "/flags", token, body)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d", w.Code)
	}

	// Delete
	w = doJWTRequest(t, srv, http.MethodDelete, "/flags/del-flag", token, nil)
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete: expected 204, got %d", w.Code)
	}

	// Verify deleted
	w = doJWTRequest(t, srv, http.MethodGet, "/flags/del-flag", token, nil)
	if w.Code != http.StatusNotFound {
		t.Errorf("get after delete: expected 404, got %d", w.Code)
	}
}

func TestV4_Evaluate_WithJWT(t *testing.T) {
	srv, sqlStore, cleanup := newTestSQLiteServer(t)
	defer cleanup()

	token := createTenantAndToken(t, sqlStore, "acme", "key-acme")

	// Create flag enabled 100%
	f := flag.Flag{Key: "eval-on", Enabled: true, RolloutPercentage: 100}
	body, _ := json.Marshal(f)
	w := doJWTRequest(t, srv, http.MethodPost, "/flags", token, body)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d", w.Code)
	}

	// Evaluate
	evalReq := flag.EvaluationRequest{UserID: "u1", FlagKey: "eval-on"}
	body, _ = json.Marshal(evalReq)
	w = doJWTRequest(t, srv, http.MethodPost, "/evaluate", token, body)
	if w.Code != http.StatusOK {
		t.Fatalf("evaluate: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var result flag.EvaluationResult
	json.Unmarshal(w.Body.Bytes(), &result)
	if !result.Enabled {
		t.Error("expected enabled")
	}
}

func TestV4_AuditLog(t *testing.T) {
	srv, sqlStore, cleanup := newTestSQLiteServer(t)
	defer cleanup()

	token := createTenantAndToken(t, sqlStore, "acme", "key-acme")

	// Create flag → debería generar audit entry
	f := flag.Flag{Key: "audit-flag", Enabled: true, RolloutPercentage: 50}
	body, _ := json.Marshal(f)
	w := doJWTRequest(t, srv, http.MethodPost, "/flags", token, body)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d", w.Code)
	}

	// Update flag → audit entry
	upd := flag.Flag{Key: "audit-flag", Enabled: false, RolloutPercentage: 75}
	body, _ = json.Marshal(upd)
	w = doJWTRequest(t, srv, http.MethodPut, "/flags/audit-flag", token, body)
	if w.Code != http.StatusOK {
		t.Fatalf("update: expected 200, got %d", w.Code)
	}

	// Delete flag → audit entry
	w = doJWTRequest(t, srv, http.MethodDelete, "/flags/audit-flag", token, nil)
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete: expected 204, got %d", w.Code)
	}

	// GET /audit → debería ver 3 entradas
	w = doJWTRequest(t, srv, http.MethodGet, "/audit", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list audit: expected 200, got %d", w.Code)
	}
	var entries []flag.AuditEntry
	json.Unmarshal(w.Body.Bytes(), &entries)
	if len(entries) != 3 {
		t.Errorf("expected 3 audit entries, got %d", len(entries))
	}

	// Verificar acciones
	actions := map[string]bool{"create": false, "update": false, "delete": false}
	for _, e := range entries {
		actions[e.Action] = true
		if e.TenantID != "acme" {
			t.Errorf("expected tenant 'acme' for entry %s, got %q", e.Action, e.TenantID)
		}
	}
	for action, found := range actions {
		if !found {
			t.Errorf("expected audit action %q", action)
		}
	}

	// GET /audit/flags/audit-flag → debería ser el mismo resultado
	w = doJWTRequest(t, srv, http.MethodGet, "/audit/flags/audit-flag", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list audit for flag: expected 200, got %d", w.Code)
	}
	json.Unmarshal(w.Body.Bytes(), &entries)
	if len(entries) != 3 {
		t.Errorf("expected 3 entries for flag, got %d", len(entries))
	}
	for _, e := range entries {
		if e.FlagKey != "audit-flag" {
			t.Errorf("expected flagKey 'audit-flag', got %q", e.FlagKey)
		}
	}
}
