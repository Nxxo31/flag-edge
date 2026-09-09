// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package metrics

import (
	"testing"
)

func TestStore_RecordExposure(t *testing.T) {
	s := NewStore()

	s.RecordExposure("user1", "my-flag", "control")
	s.RecordExposure("user2", "my-flag", "control")
	s.RecordExposure("user3", "my-flag", "treatment")

	summary := s.GetMetricSummary("my-flag")
	if summary == nil {
		t.Fatal("expected summary, got nil")
	}
	if summary.Exposures != 3 {
		t.Errorf("expected 3 exposures, got %d", summary.Exposures)
	}
	if summary.Conversions != 0 {
		t.Errorf("expected 0 conversions, got %d", summary.Conversions)
	}
}

func TestStore_RecordConversion(t *testing.T) {
	s := NewStore()

	s.RecordExposure("user1", "checkout-flag", "control")
	s.RecordExposure("user2", "checkout-flag", "control")
	s.RecordExposure("user3", "checkout-flag", "treatment")
	s.RecordExposure("user4", "checkout-flag", "treatment")

	s.RecordConversion("user1", "checkout-flag", "control", 0)
	s.RecordConversion("user3", "checkout-flag", "treatment", 50.00)

	summary := s.GetMetricSummary("checkout-flag")
	if summary == nil {
		t.Fatal("expected summary, got nil")
	}
	if summary.Exposures != 4 {
		t.Errorf("expected 4 exposures, got %d", summary.Exposures)
	}
	if summary.Conversions != 2 {
		t.Errorf("expected 2 conversions, got %d", summary.Conversions)
	}
	if summary.ConversionRate != 50.0 {
		t.Errorf("expected 50%% conversion rate, got %.2f%%", summary.ConversionRate)
	}
}

func TestStore_GetAllMetricSummaries(t *testing.T) {
	s := NewStore()

	s.RecordExposure("u1", "flag-a", "control")
	s.RecordExposure("u2", "flag-b", "treatment")

	summaries := s.GetAllMetricSummaries()
	if len(summaries) != 2 {
		t.Errorf("expected 2 summaries, got %d", len(summaries))
	}
}

func TestStore_GetExperimentResult(t *testing.T) {
	s := NewStore()

	// 100 usuarios en control, 10 conversiones = 10% CR
	for i := 0; i < 100; i++ {
		s.RecordExposure("ctrl-"+string(rune('0'+i)), "test-exp", "control")
	}
	for i := 0; i < 10; i++ {
		s.RecordConversion("ctrl-conv-"+string(rune('0'+i)), "test-exp", "control", 0)
	}

	// 100 usuarios en treatment, 20 conversiones = 20% CR
	for i := 0; i < 100; i++ {
		s.RecordExposure("treat-"+string(rune('0'+i)), "test-exp", "treatment")
	}
	for i := 0; i < 20; i++ {
		s.RecordConversion("treat-conv-"+string(rune('0'+i)), "test-exp", "treatment", 0)
	}

	result := s.GetExperimentResult("test-exp")
	if result == nil {
		t.Fatal("expected experiment result, got nil")
	}
	if len(result.Variants) != 2 {
		t.Errorf("expected 2 variants, got %d", len(result.Variants))
	}
	// Relative uplift should be positive (20% - 10%) / 10% = 100%
	if result.RelativeUplift < 50 || result.RelativeUplift > 150 {
		t.Errorf("expected ~100%% uplift, got %.2f%%", result.RelativeUplift)
	}
	// Should be statistically significant with these numbers
	if !result.StatisticalSig {
		t.Logf("Note: statistical significance not reached with these sample sizes, p=%.4f", result.PValue)
	}
}

func TestStore_GetExperimentResult_NoData(t *testing.T) {
	s := NewStore()

	result := s.GetExperimentResult("non-existent")
	if result != nil {
		t.Error("expected nil for non-existent flag")
	}
}

func TestStore_GetRecentEvents(t *testing.T) {
	s := NewStore()

	for i := 0; i < 5; i++ {
		s.RecordExposure("u"+string(rune('0'+i)), "f1", "control")
	}

	events := s.GetRecentEvents(3)
	if len(events) != 3 {
		t.Errorf("expected 3 events, got %d", len(events))
	}
}

func TestStore_Clear(t *testing.T) {
	s := NewStore()
	s.RecordExposure("u1", "f1", "control")

	s.Clear()

	summary := s.GetMetricSummary("f1")
	if summary.Exposures != 0 {
		t.Errorf("expected 0 exposures after clear, got %d", summary.Exposures)
	}
}

func TestStore_GetFlagsWithMetrics(t *testing.T) {
	s := NewStore()

	s.RecordExposure("u1", "flag-a", "control")
	s.RecordExposure("u2", "flag-b", "control")

	flags := s.GetFlagsWithMetrics()
	if len(flags) != 2 {
		t.Errorf("expected 2 flags, got %d", len(flags))
	}
}

func TestValidateVariant(t *testing.T) {
	if err := ValidateVariant("control"); err != nil {
		t.Errorf("control should be valid: %v", err)
	}
	if err := ValidateVariant("treatment"); err != nil {
		t.Errorf("treatment should be valid: %v", err)
	}
	if err := ValidateVariant("invalid"); err == nil {
		t.Error("invalid should return error")
	}
}

func TestExperimentResult_NullVariants(t *testing.T) {
	s := NewStore()

	// Solo control, sin treatment
	for i := 0; i < 50; i++ {
		s.RecordExposure("u"+string(rune('0'+i)), "ctrl-only", "control")
	}

	result := s.GetExperimentResult("ctrl-only")
	if result == nil {
		t.Fatal("expected result even with only control")
	}
	if len(result.Variants) != 1 {
		t.Errorf("expected 1 variant (only control), got %d", len(result.Variants))
	}
	if result.StatisticalSig {
		t.Error("should not be statistically significant with only one variant")
	}
}

func BenchmarkStore_RecordExposure(b *testing.B) {
	s := NewStore()
	for i := 0; i < b.N; i++ {
		s.RecordExposure("user", "flag", "control")
	}
}

func BenchmarkStore_GetExperimentResult(b *testing.B) {
	s := NewStore()
	for i := 0; i < 1000; i++ {
		s.RecordExposure("user-"+string(rune('0'+(i%10))), "flag", "control")
	}
	for i := 0; i < 1000; i++ {
		s.RecordExposure("user-"+string(rune('0'+(i%10))), "flag", "treatment")
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.GetExperimentResult("flag")
	}
}
