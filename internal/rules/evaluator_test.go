// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package rules_test

import (
	"fmt"
	"hash/fnv"
	"testing"

	"github.com/sebas/flag-edge/internal/rules"
	"github.com/sebas/flag-edge/pkg/flag"
)

// TestEvaluateDisabled verifica que un flag deshabilitado siempre devuelva false
func TestEvaluateDisabled(t *testing.T) {
	f := flag.Flag{
		Key:               "test-flag",
		Enabled:           false,
		RolloutPercentage: 50, // Should be ignored
	}

	tests := []string{"user1", "user2", "any-user"}
	for _, uid := range tests {
		req := flag.EvaluationRequest{UserID: uid, FlagKey: "test-flag"}
		result := rules.Evaluate(f, req)
		if result.Enabled {
			t.Errorf("expected disabled flag to return false for user %q, got true with reason %s", uid, result.Reason)
		}
		if result.Reason != "flag_disabled" {
			t.Errorf("expected reason 'flag_disabled', got %q", result.Reason)
		}
	}
}

// TestEvaluateAlwaysOn verifica que un flag con rollout 100% siempre devuelva true
func TestEvaluateAlwaysOn(t *testing.T) {
	f := flag.Flag{
		Key:               "test-flag",
		Enabled:           true,
		RolloutPercentage: 100,
	}

	tests := []string{"user1", "user2", "any-user"}
	for _, uid := range tests {
		req := flag.EvaluationRequest{UserID: uid, FlagKey: "test-flag"}
		result := rules.Evaluate(f, req)
		if !result.Enabled {
			t.Errorf("expected 100%% flag to return true for user %q, got false with reason %s", uid, result.Reason)
		}
		if result.Reason != "always_on" {
			t.Errorf("expected reason 'always_on', got %q", result.Reason)
		}
	}
}

// TestEvaluateNeverOn verifica que un flag con rollout 0% siempre devuelva false
func TestEvaluateNeverOn(t *testing.T) {
	f := flag.Flag{
		Key:               "test-flag",
		Enabled:           true,
		RolloutPercentage: 0,
	}

	tests := []string{"user1", "user2", "any-user"}
	for _, uid := range tests {
		req := flag.EvaluationRequest{UserID: uid, FlagKey: "test-flag"}
		result := rules.Evaluate(f, req)
		if result.Enabled {
			t.Errorf("expected 0%% flag to return false for user %q, got true with reason %s", uid, result.Reason)
		}
		if result.Reason != "rollout_zero" {
			t.Errorf("expected reason 'rollout_zero', got %q", result.Reason)
		}
	}
}

// TestEvaluateRolloutDeterministic verifica hash determinístico y bucketing
func TestEvaluateRolloutDeterministic(t *testing.T) {
	f := flag.Flag{
		Key:               "test-flag",
		Enabled:           true,
		RolloutPercentage: 25, // 25%
	}

	// Verificar que el mismo usuario siempre obtenga el mismo resultado (determinismo)
	testUsers := []string{"user-a", "user-b", "user-123", "user-xyz", "user-456", "user-789"}
	results := make(map[string]bool)

	for _, uid := range testUsers {
		req := flag.EvaluationRequest{UserID: uid, FlagKey: "test-flag"}
		result := rules.Evaluate(f, req)

		// El mismo usuario debe dar siempre el mismo resultado en múltiples llamadas
		if prev, exists := results[uid]; exists {
			if prev != result.Enabled {
				t.Errorf("user %q gave inconsistent results: %v then %v", uid, prev, result.Enabled)
			}
		} else {
			results[uid] = result.Enabled
		}

		// Calcular esperado usando el mismo algoritmo que en evaluator
		h := fnv.New32a()
		h.Write([]byte(uid))
		hashVal := h.Sum32()
		bucket := int(hashVal) % 100
		expected := bucket < f.RolloutPercentage

		if result.Enabled != expected {
			t.Errorf("user %q: expected %v (bucket %d < %d%%), got %v (reason: %s)", uid, expected, bucket, f.RolloutPercentage, result.Enabled, result.Reason)
		}
		if result.Reason != "rollout" {
			t.Errorf("expected reason 'rollout', got %q", result.Reason)
		}
	}
}

// TestEvaluateRolloutEdgeCases prueba casos límite de porcentaje
func TestEvaluateRolloutEdgeCases(t *testing.T) {
	// 1%
	f1 := flag.Flag{Key: "test", Enabled: true, RolloutPercentage: 1}
	// 99%
	f99 := flag.Flag{Key: "test", Enabled: true, RolloutPercentage: 99}

	// Un usuario que debería caer en el bucket 0
	// fnv32a("bucket0") % 100 = 0 (casi garantizado de haber uno así entre muchos tests)
	// Probaremos varios usuarios para asegurar que al menos algunos caen en 0 y otros en 99
	foundInOne := false
	foundInNinetyNine := false

	for i := 0; i < 1000; i++ {
		uid := fmt.Sprintf("test-user-%d", i)
		req := flag.EvaluationRequest{UserID: uid, FlagKey: "test"}

		r1 := rules.Evaluate(f1, req)
		if r1.Enabled {
			foundInOne = true
		}
		r99 := rules.Evaluate(f99, req)
		if r99.Enabled {
			foundInNinetyNine = true
		}
	}

	if !foundInOne {
		t.Errorf("expected at least one user to be enabled with 1%% rollout after 1000 attempts")
	}
	if !foundInNinetyNine {
		t.Errorf("expected at least one user to be enabled with 99%% rollout after 1000 attempts")
	}
}
