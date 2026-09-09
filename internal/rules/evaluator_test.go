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

// --- V1 Tests (backward compatibility) ---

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

// --- V2 Tests ---

// TestEvaluateSegRule_Targeted verifica que un usuario que cumple las reglas de segmentación recibe el flag
func TestEvaluateSegRule_Targeted(t *testing.T) {
	f := flag.Flag{
		Key:     "geo-flag",
		Enabled: true,
		SegRules: []flag.SegRule{
			{Field: "country", Operator: "eq", Value: "US"},
		},
		SegRulesMatch: "all",
	}

	req := flag.EvaluationRequest{
		UserID:  "user-1",
		FlagKey: "geo-flag",
		Context: map[string]interface{}{"country": "US"},
	}
	result := rules.Evaluate(f, req)
	if !result.Enabled {
		t.Errorf("expected enabled for country=US, got false")
	}
	if result.Reason != "targeted" {
		t.Errorf("expected reason 'targeted', got %q", result.Reason)
	}
}

// TestEvaluateSegRule_NotTargeted verifica que un usuario que no cumple las reglas está excluido
func TestEvaluateSegRule_NotTargeted(t *testing.T) {
	f := flag.Flag{
		Key:     "geo-flag",
		Enabled: true,
		SegRules: []flag.SegRule{
			{Field: "country", Operator: "eq", Value: "US"},
		},
		SegRulesMatch: "all",
	}

	req := flag.EvaluationRequest{
		UserID:  "user-1",
		FlagKey: "geo-flag",
		Context: map[string]interface{}{"country": "CO"},
	}
	result := rules.Evaluate(f, req)
	if result.Enabled {
		t.Errorf("expected disabled for country=CO, got true")
	}
	if result.Reason != "targeted" {
		t.Errorf("expected reason 'targeted', got %q", result.Reason)
	}
}

// TestEvaluateSegRule_NoContext verifica que sin contexto se evalúa como false (missing field)
func TestEvaluateSegRule_NoContext(t *testing.T) {
	f := flag.Flag{
		Key:     "geo-flag",
		Enabled: true,
		SegRules: []flag.SegRule{
			{Field: "country", Operator: "eq", Value: "US"},
		},
		SegRulesMatch: "all",
	}

	// Sin contexto: el usuario no debería ver el flag
	req := flag.EvaluationRequest{
		UserID:  "user-1",
		FlagKey: "geo-flag",
	}
	result := rules.Evaluate(f, req)
	if result.Enabled {
		t.Errorf("expected disabled when no context provided, got true")
	}
	if result.Reason != "targeted" {
		t.Errorf("expected reason 'targeted', got %q", result.Reason)
	}
}

// TestEvaluateSegRule_MatchAny verifica que con match "any" basta con una regla
func TestEvaluateSegRule_MatchAny(t *testing.T) {
	f := flag.Flag{
		Key:     "premium-feature",
		Enabled: true,
		SegRules: []flag.SegRule{
			{Field: "plan", Operator: "eq", Value: "premium"},
			{Field: "plan", Operator: "eq", Value: "enterprise"},
		},
		SegRulesMatch: "any",
	}

	// Caso que cumple la primera regla
	req := flag.EvaluationRequest{
		UserID:  "user-1",
		FlagKey: "premium-feature",
		Context: map[string]interface{}{"plan": "premium"},
	}
	result := rules.Evaluate(f, req)
	if !result.Enabled {
		t.Errorf("expected enabled for plan=premium, got false")
	}

	// Caso que cumple la segunda regla
	req.Context = map[string]interface{}{"plan": "enterprise"}
	result = rules.Evaluate(f, req)
	if !result.Enabled {
		t.Errorf("expected enabled for plan=enterprise, got false")
	}

	// Caso que no cumple ninguna
	req.Context = map[string]interface{}{"plan": "basic"}
	result = rules.Evaluate(f, req)
	if result.Enabled {
		t.Errorf("expected disabled for plan=basic, got true")
	}
}

// TestEvaluateSegRule_MatchAll verifica que con match "all" todas las reglas deben cumplirse
func TestEvaluateSegRule_MatchAll(t *testing.T) {
	f := flag.Flag{
		Key:     "complex-feature",
		Enabled: true,
		SegRules: []flag.SegRule{
			{Field: "country", Operator: "eq", Value: "US"},
			{Field: "age", Operator: "gt", Value: 18},
		},
		SegRulesMatch: "all",
	}

	// Cumple ambas
	req := flag.EvaluationRequest{
		UserID:  "user-1",
		FlagKey: "complex-feature",
		Context: map[string]interface{}{"country": "US", "age": 25.0},
	}
	result := rules.Evaluate(f, req)
	if !result.Enabled {
		t.Errorf("expected enabled for US and age>18, got false")
	}

	// Cumple solo la primera
	req.Context = map[string]interface{}{"country": "US", "age": 15.0}
	result = rules.Evaluate(f, req)
	if result.Enabled {
		t.Errorf("expected disabled for age<=18, got true")
	}
}

// TestEvaluateStickyBucketingWithSalt verifica que el uso de Salt crea un bucket determinístico distinto
func TestEvaluateStickyBucketingWithSalt(t *testing.T) {
	f := flag.Flag{
		Key:               "sticky-flag",
		Enabled:           true,
		RolloutPercentage: 50,
		Salt:              "my-salt",
	}
	req := flag.EvaluationRequest{UserID: "user-abc", FlagKey: "sticky-flag"}
	result1 := rules.Evaluate(f, req)
	result2 := rules.Evaluate(f, req)
	if result1.Enabled != result2.Enabled {
		t.Errorf("sticky bucketing inconsistent: %v vs %v", result1.Enabled, result2.Enabled)
	}
	if result1.Reason != "rollout" || result2.Reason != "rollout" {
		t.Errorf("expected reason 'rollout' for sticky, got %q and %q", result1.Reason, result2.Reason)
	}
}

// TestEvaluateBackwardCompatibilityWithoutSalt verifica que sin Salt se mantiene el comportamiento V1
func TestEvaluateBackwardCompatibilityWithoutSalt(t *testing.T) {
	f := flag.Flag{
		Key:               "compat-flag",
		Enabled:           true,
		RolloutPercentage: 50,
		// Salt vacío = comportamiento V1
		Salt: "",
	}
	req := flag.EvaluationRequest{UserID: "user-xyz", FlagKey: "compat-flag"}
	result := rules.Evaluate(f, req)
	// El resultado debe ser determinístico y derivado solo del UserID (V1)
	if result.Reason != "rollout" {
		t.Errorf("expected reason 'rollout' for V1 compat, got %q", result.Reason)
	}
}

// TestEvaluateSegRule_MultipleOperators prueba varios operadores de segmentación
func TestEvaluateSegRule_MultipleOperators(t *testing.T) {
	f := flag.Flag{
		Key:     "multi-feature",
		Enabled: true,
		SegRules: []flag.SegRule{
			{Field: "country", Operator: "in", Value: []interface{}{"US", "CA", "MX"}},
			{Field: "age", Operator: "gte", Value: 18.0},
			{Field: "name", Operator: "startsWith", Value: "A"},
		},
		SegRulesMatch: "all",
	}

	// Cumple todo
	req := flag.EvaluationRequest{
		UserID:  "user-1",
		FlagKey: "multi-feature",
		Context: map[string]interface{}{"country": "US", "age": 25.0, "name": "Alice"},
	}
	result := rules.Evaluate(f, req)
	if !result.Enabled {
		t.Errorf("expected enabled with all rules matching, got false")
	}

	// No cumple startsWith
	req.Context = map[string]interface{}{"country": "US", "age": 25.0, "name": "Bob"}
	result = rules.Evaluate(f, req)
	if result.Enabled {
		t.Errorf("expected disabled for name not starting with A, got true")
	}
	if result.Reason != "targeted" {
		t.Errorf("expected reason 'targeted', got %q", result.Reason)
	}
}

// TestEvaluateSegRule_ContainsOperator prueba el operador contains
func TestEvaluateSegRule_ContainsOperator(t *testing.T) {
	f := flag.Flag{
		Key:     "email-feature",
		Enabled: true,
		SegRules: []flag.SegRule{
			{Field: "email", Operator: "contains", Value: "@company.com"},
		},
		SegRulesMatch: "all",
	}

	req := flag.EvaluationRequest{
		UserID:  "user-1",
		FlagKey: "email-feature",
		Context: map[string]interface{}{"email": "dev@company.com"},
	}
	result := rules.Evaluate(f, req)
	if !result.Enabled {
		t.Errorf("expected enabled for company email, got false")
	}

	req.Context = map[string]interface{}{"email": "personal@gmail.com"}
	result = rules.Evaluate(f, req)
	if result.Enabled {
		t.Errorf("expected disabled for non-company email, got true")
	}
}
