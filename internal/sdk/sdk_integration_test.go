// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package sdk

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/sebas/flag-edge/internal/server"
	"github.com/sebas/flag-edge/internal/store"
	"github.com/sebas/flag-edge/pkg/flag"
)

const testAPIKey = "sdk-integration-test-key"

func TestMain(m *testing.M) {
	os.Setenv("FLAGEDGE_API_KEY", testAPIKey)
	os.Exit(m.Run())
}

// setupTestServer crea un servidor de prueba con datos iniciales
func setupTestServer(t *testing.T) (*httptest.Server, *server.Server) {
	s := store.NewMemory()
	srv := server.NewServer(s)

	ts := httptest.NewServer(srv.Handler())
	return ts, srv
}

func createFlag(ts *httptest.Server, f flag.Flag) {
	body, _ := json.Marshal(f)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/flags", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", testAPIKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		// test server may not be running, skip
		return
	}
	resp.Body.Close()
}

func TestSDK_PollAndEvaluate(t *testing.T) {
	ts, _ := setupTestServer(t)
	defer ts.Close()

	// Crear flags en el servidor
	flags := []flag.Flag{
		{Key: "poll-flag-1", Enabled: true, RolloutPercentage: 100},
		{Key: "poll-flag-2", Enabled: false, RolloutPercentage: 50},
		{Key: "poll-flag-3", Enabled: true, RolloutPercentage: 50},
	}
	for _, f := range flags {
		createFlag(ts, f)
	}

	// SDK polling
	client := NewClient(ts.URL)
	if err := client.Poll(); err != nil {
		t.Fatalf("Poll failed: %v", err)
	}

	// Verificar que SDK tiene los flags en cache
	for _, f := range flags {
		got, err := client.GetFlag(f.Key)
		if err != nil {
			t.Errorf("GetFlag(%q) failed: %v", f.Key, err)
			continue
		}
		if got.Enabled != f.Enabled {
			t.Errorf("flag %q Enabled: expected %v, got %v", f.Key, f.Enabled, got.Enabled)
		}
		if got.RolloutPercentage != f.RolloutPercentage {
			t.Errorf("flag %q RolloutPercentage: expected %d, got %d", f.Key, f.RolloutPercentage, got.RolloutPercentage)
		}
	}
}

func TestSDK_EvaluateLocal(t *testing.T) {
	ts, _ := setupTestServer(t)
	defer ts.Close()

	// Flag 100% rollout
	createFlag(ts, flag.Flag{Key: "eval-100", Enabled: true, RolloutPercentage: 100})
	// Flag 0% rollout
	createFlag(ts, flag.Flag{Key: "eval-0", Enabled: true, RolloutPercentage: 0})
	// Flag 50% rollout
	createFlag(ts, flag.Flag{Key: "eval-50", Enabled: true, RolloutPercentage: 50})
	// Flag disabled
	createFlag(ts, flag.Flag{Key: "eval-disabled", Enabled: false, RolloutPercentage: 100})

	client := NewClient(ts.URL)
	if err := client.Poll(); err != nil {
		t.Fatalf("Poll failed: %v", err)
	}

	// 100% siempre true
	result, _ := client.Evaluate("user-1", "eval-100")
	if !result.Enabled {
		t.Errorf("100%% flag should be enabled for user-1")
	}
	if result.Reason != "always_on" {
		t.Errorf("expected reason 'always_on', got %q", result.Reason)
	}

	// 0% siempre false
	result, _ = client.Evaluate("user-1", "eval-0")
	if result.Enabled {
		t.Errorf("0%% flag should be disabled")
	}
	if result.Reason != "rollout_zero" {
		t.Errorf("expected reason 'rollout_zero', got %q", result.Reason)
	}

	// disabled siempre false
	result, _ = client.Evaluate("user-1", "eval-disabled")
	if result.Enabled {
		t.Errorf("disabled flag should be enabled")
	}
	if result.Reason != "flag_disabled" {
		t.Errorf("expected reason 'flag_disabled', got %q", result.Reason)
	}

	// 50% determinístico: mismo usuario siempre mismo resultado
	result1, _ := client.Evaluate("deterministic-user", "eval-50")
	result2, _ := client.Evaluate("deterministic-user", "eval-50")
	if result1.Enabled != result2.Enabled {
		t.Errorf("same user should get same result: %v != %v", result1.Enabled, result2.Enabled)
	}
	if result1.Reason != "rollout" || result2.Reason != "rollout" {
		t.Errorf("expected reason 'rollout' for 50%% flag")
	}
}

func TestSDK_FlagNotInSnapshot(t *testing.T) {
	ts, _ := setupTestServer(t)
	defer ts.Close()

	// Sin crear ningún flag
	client := NewClient(ts.URL)
	if err := client.Poll(); err != nil {
		t.Fatalf("Poll failed: %v", err)
	}

	_, err := client.GetFlag("non-existent")
	if err == nil {
		t.Errorf("expected error for non-existent flag in snapshot")
	}

	_, err = client.Evaluate("user-1", "non-existent")
	if err == nil {
		t.Errorf("expected error evaluating non-existent flag")
	}
}

func TestSDK_EmptySnapshot(t *testing.T) {
	ts, _ := setupTestServer(t)
	defer ts.Close()

	client := NewClient(ts.URL)
	if err := client.Poll(); err != nil {
		t.Fatalf("Poll should succeed on empty server: %v", err)
	}

	flags := client.flags
	if len(flags) != 0 {
		t.Errorf("expected 0 flags in snapshot, got %d", len(flags))
	}
}

func TestSDK_PollRefreshesSnapshot(t *testing.T) {
	ts, _ := setupTestServer(t)
	defer ts.Close()

	client := NewClient(ts.URL)

	// Primer poll vacío
	if err := client.Poll(); err != nil {
		t.Fatalf("first Poll failed: %v", err)
	}

	// Crear un flag después del primer poll
	createFlag(ts, flag.Flag{Key: "refresh-flag", Enabled: true, RolloutPercentage: 75})

	// Segundo poll debería traerse el nuevo flag
	if err := client.Poll(); err != nil {
		t.Fatalf("second Poll failed: %v", err)
	}

	f, err := client.GetFlag("refresh-flag")
	if err != nil {
		t.Errorf("flag should be in snapshot after refresh")
	}
	if f.RolloutPercentage != 75 {
		t.Errorf("expected RolloutPercentage=75, got %d", f.RolloutPercentage)
	}
}
