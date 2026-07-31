// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/sebas/flag-edge/internal/store"
	"github.com/sebas/flag-edge/pkg/flag"
)

const testAPIKey = "server-integration-test-key"

func TestMain(m *testing.M) {
	os.Setenv("FLAGEDGE_API_KEY", testAPIKey)
	os.Exit(m.Run())
}

func newTestServer() *Server {
	return NewServer(store.NewMemory())
}

// doPOST envía un POST con la API key configurada
func doPOST(t *testing.T, srv *Server, path string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", testAPIKey)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	return w
}

// doPUT envía un PUT con la API key configurada
func doPUT(t *testing.T, srv *Server, path string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPut, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", testAPIKey)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	return w
}

// doDELETE envía un DELETE con la API key configurada
func doDELETE(t *testing.T, srv *Server, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodDelete, path, nil)
	req.Header.Set("X-API-Key", testAPIKey)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	return w
}

// doGET envía un GET (no requiere auth)
func doGET(t *testing.T, srv *Server, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	return w
}

func TestServer_Health(t *testing.T) {
	srv := newTestServer()
	w := doGET(t, srv, "/health")

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}
	var resp map[string]string
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["status"] != "ok" {
		t.Errorf("expected status 'ok', got %q", resp["status"])
	}
}

func TestServer_Health_NoAuth(t *testing.T) {
	srv := newTestServer()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("health should be public, got %d", w.Code)
	}
}

func TestServer_CRUD_Flag(t *testing.T) {
	srv := newTestServer()

	// Create
	f := flag.Flag{Key: "test-flag", Enabled: true, RolloutPercentage: 50}
	body, _ := json.Marshal(f)
	w := doPOST(t, srv, "/flags", body)

	if w.Code != http.StatusCreated {
		t.Fatalf("create flag: expected 201, got %d: %s", w.Code, w.Body.String())
	}

	// Read
	w = doGET(t, srv, "/flags/test-flag")
	if w.Code != http.StatusOK {
		t.Fatalf("get flag: expected 200, got %d", w.Code)
	}
	var gotten flag.Flag
	json.Unmarshal(w.Body.Bytes(), &gotten)
	if gotten.Key != "test-flag" || !gotten.Enabled || gotten.RolloutPercentage != 50 {
		t.Errorf("unexpected flag: %+v", gotten)
	}

	// Update
	f.Enabled = false
	f.RolloutPercentage = 75
	body, _ = json.Marshal(f)
	w = doPUT(t, srv, "/flags/test-flag", body)

	if w.Code != http.StatusOK {
		t.Fatalf("update flag: expected 200, got %d", w.Code)
	}
	var updated flag.Flag
	json.Unmarshal(w.Body.Bytes(), &updated)
	if updated.Enabled != false || updated.RolloutPercentage != 75 {
		t.Errorf("update did not apply: %+v", updated)
	}

	// Delete
	w = doDELETE(t, srv, "/flags/test-flag")
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete flag: expected 204, got %d", w.Code)
	}

	// Verify deleted
	w = doGET(t, srv, "/flags/test-flag")
	if w.Code != http.StatusNotFound {
		t.Errorf("get after delete: expected 404, got %d", w.Code)
	}
}

func TestServer_CreateFlag_Duplicate(t *testing.T) {
	srv := newTestServer()

	f := flag.Flag{Key: "dup", Enabled: true, RolloutPercentage: 0}
	body, _ := json.Marshal(f)

	w := doPOST(t, srv, "/flags", body)
	if w.Code != http.StatusCreated {
		t.Fatalf("first create: expected 201, got %d", w.Code)
	}

	w = doPOST(t, srv, "/flags", body)
	if w.Code != http.StatusConflict {
		t.Errorf("duplicate create: expected 409, got %d", w.Code)
	}
}

func TestServer_UpdateFlag_NotFound(t *testing.T) {
	srv := newTestServer()

	f := flag.Flag{Key: "not-exists", Enabled: true, RolloutPercentage: 0}
	body, _ := json.Marshal(f)
	w := doPUT(t, srv, "/flags/not-exists", body)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestServer_DeleteFlag_NotFound(t *testing.T) {
	srv := newTestServer()

	w := doDELETE(t, srv, "/flags/not-exists")
	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestServer_CreateFlag_Unauthorized(t *testing.T) {
	srv := newTestServer()

	f := flag.Flag{Key: "no-auth", Enabled: true, RolloutPercentage: 0}
	body, _ := json.Marshal(f)
	req := httptest.NewRequest(http.MethodPost, "/flags", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	// Sin X-API-Key
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without API key, got %d", w.Code)
	}
}

func TestServer_GetConfig(t *testing.T) {
	srv := newTestServer()

	// Empty config
	w := doGET(t, srv, "/config")
	if w.Code != http.StatusOK {
		t.Fatalf("get config: expected 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected content-type application/json, got %q", ct)
	}

	var snapshot flag.ConfigSnapshot
	json.Unmarshal(w.Body.Bytes(), &snapshot)
	if len(snapshot.Flags) != 0 {
		t.Errorf("expected empty flags, got %d", len(snapshot.Flags))
	}
	if snapshot.Generated.IsZero() {
		t.Errorf("generated should not be zero")
	}

	// Add flag, verify config includes it
	f := flag.Flag{Key: "test", Enabled: true, RolloutPercentage: 100}
	body, _ := json.Marshal(f)
	w = doPOST(t, srv, "/flags", body)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d", w.Code)
	}

	w = doGET(t, srv, "/config")
	json.Unmarshal(w.Body.Bytes(), &snapshot)
	if len(snapshot.Flags) != 1 {
		t.Errorf("expected 1 flag in config, got %d", len(snapshot.Flags))
	}
	if snapshot.Flags[0].Key != "test" {
		t.Errorf("expected key 'test', got %q", snapshot.Flags[0].Key)
	}
}

func TestServer_Evaluate(t *testing.T) {
	srv := newTestServer()

	f := flag.Flag{Key: "on-flag", Enabled: true, RolloutPercentage: 100}
	body, _ := json.Marshal(f)
	w := doPOST(t, srv, "/flags", body)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d", w.Code)
	}

	evalReq := flag.EvaluationRequest{UserID: "user1", FlagKey: "on-flag"}
	body, _ = json.Marshal(evalReq)
	w = doPOST(t, srv, "/evaluate", body)

	if w.Code != http.StatusOK {
		t.Fatalf("evaluate: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var result flag.EvaluationResult
	json.Unmarshal(w.Body.Bytes(), &result)
	if !result.Enabled {
		t.Errorf("expected enabled, got false")
	}
	if result.Reason != "always_on" {
		t.Errorf("expected reason 'always_on', got %q", result.Reason)
	}
}

func TestServer_Evaluate_Disabled(t *testing.T) {
	srv := newTestServer()

	f := flag.Flag{Key: "off-flag", Enabled: false, RolloutPercentage: 100}
	body, _ := json.Marshal(f)
	w := doPOST(t, srv, "/flags", body)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d", w.Code)
	}

	evalReq := flag.EvaluationRequest{UserID: "user1", FlagKey: "off-flag"}
	body, _ = json.Marshal(evalReq)
	w = doPOST(t, srv, "/evaluate", body)

	var result flag.EvaluationResult
	json.Unmarshal(w.Body.Bytes(), &result)
	if result.Enabled {
		t.Errorf("expected disabled, got enabled")
	}
	if result.Reason != "flag_disabled" {
		t.Errorf("expected reason 'flag_disabled', got %q", result.Reason)
	}
}

func TestServer_Evaluate_NotFound(t *testing.T) {
	srv := newTestServer()

	evalReq := flag.EvaluationRequest{UserID: "user1", FlagKey: "non-existent"}
	body, _ := json.Marshal(evalReq)
	w := doPOST(t, srv, "/evaluate", body)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestServer_ListFlags(t *testing.T) {
	srv := newTestServer()

	for i := 0; i < 3; i++ {
		f := flag.Flag{Key: string(rune('a' + i)), Enabled: true, RolloutPercentage: i * 33}
		body, _ := json.Marshal(f)
		w := doPOST(t, srv, "/flags", body)
		if w.Code != http.StatusCreated {
			t.Fatalf("create %d: expected 201, got %d", i, w.Code)
		}
	}

	w := doGET(t, srv, "/flags")
	var flags []flag.Flag
	json.Unmarshal(w.Body.Bytes(), &flags)
	if len(flags) != 3 {
		t.Errorf("expected 3 flags, got %d", len(flags))
	}
}

func TestServer_InvalidRolloutPercentage(t *testing.T) {
	srv := newTestServer()

	f := flag.Flag{Key: "bad", Enabled: true, RolloutPercentage: 150}
	body, _ := json.Marshal(f)
	w := doPOST(t, srv, "/flags", body)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid percentage, got %d", w.Code)
	}
}

// --- V2 Tests ---

func TestServer_EvaluateWithContext_V2(t *testing.T) {
	srv := newTestServer()

	f := flag.Flag{
		Key:     "geo-feature",
		Enabled: true,
		SegRules: []flag.SegRule{
			{Field: "country", Operator: "eq", Value: "US"},
		},
		SegRulesMatch: "all",
	}
	body, _ := json.Marshal(f)
	w := doPOST(t, srv, "/flags", body)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d", w.Code)
	}

	// Evaluate with context: US
	evalReq := flag.EvaluationRequest{
		UserID:  "user1",
		FlagKey: "geo-feature",
		Context: map[string]interface{}{"country": "US"},
	}
	body, _ = json.Marshal(evalReq)
	w = doPOST(t, srv, "/evaluate", body)
	if w.Code != http.StatusOK {
		t.Fatalf("evaluate: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var result flag.EvaluationResult
	json.Unmarshal(w.Body.Bytes(), &result)
	if !result.Enabled {
		t.Errorf("expected enabled for US, got false")
	}
	if result.Reason != "targeted" {
		t.Errorf("expected reason 'targeted', got %q", result.Reason)
	}

	// Evaluate with context: CO (no targeted)
	evalReq.Context = map[string]interface{}{"country": "CO"}
	body, _ = json.Marshal(evalReq)
	w = doPOST(t, srv, "/evaluate", body)
	if w.Code != http.StatusOK {
		t.Fatalf("evaluate: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	json.Unmarshal(w.Body.Bytes(), &result)
	if result.Enabled {
		t.Errorf("expected disabled for CO, got enabled")
	}
	if result.Reason != "targeted" {
		t.Errorf("expected reason 'targeted', got %q", result.Reason)
	}
}

func TestServer_StickyBucketing_V2(t *testing.T) {
	srv := newTestServer()

	f := flag.Flag{
		Key:               "sticky-rollout",
		Enabled:           true,
		RolloutPercentage: 50,
		Salt:              "my-salt",
	}
	body, _ := json.Marshal(f)
	w := doPOST(t, srv, "/flags", body)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d", w.Code)
	}

	// Probamos varios usuarios para verificar determinismos
	seenEnabled := false
	seenDisabled := false
	for i := 0; i < 20; i++ {
		uid := fmt.Sprintf("user-%d", i)
		evalReq := flag.EvaluationRequest{UserID: uid, FlagKey: "sticky-rollout"}
		body, _ = json.Marshal(evalReq)
		w = doPOST(t, srv, "/evaluate", body)
		if w.Code != http.StatusOK {
			t.Fatalf("evaluate: expected 200, got %d", w.Code)
		}
		var result flag.EvaluationResult
		json.Unmarshal(w.Body.Bytes(), &result)
		if result.Enabled {
			seenEnabled = true
		} else {
			seenDisabled = true
		}
	}
	if !seenEnabled {
		t.Errorf("expected at least one enabled user")
	}
	if !seenDisabled {
		t.Errorf("expected at least one disabled user_CYCLE")
	}
}
