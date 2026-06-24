// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package metrics

import (
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/sebas/flag-edge/pkg/flag"
)

// Store implementa almacenamiento en memoria para métricas de experimentos
type Store struct {
	mu      sync.RWMutex
	events  []flag.MetricEvent
	buckets map[string]map[string]*variantStats // flagKey -> variant -> stats
}

type variantStats struct {
	exposures   int64
	conversions int64
}

// NewStore crea una nueva instancia del store de métricas
func NewStore() *Store {
	return &Store{
		events:  make([]flag.MetricEvent, 0),
		buckets: make(map[string]map[string]*variantStats),
	}
}

func (s *Store) getOrCreateVariantBucket(flagKey, variant string) *variantStats {
	if _, ok := s.buckets[flagKey]; !ok {
		s.buckets[flagKey] = make(map[string]*variantStats)
	}
	if s.buckets[flagKey][variant] == nil {
		s.buckets[flagKey][variant] = &variantStats{}
	}
	return s.buckets[flagKey][variant]
}

// RecordExposure registra un evento de exposición a un experimento
func (s *Store) RecordExposure(userID, flagKey, variant string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	event := flag.MetricEvent{
		ID:        uuid.New().String(),
		Timestamp: time.Now(),
		EventType: flag.MetricEventExposure,
		UserID:    userID,
		FlagKey:   flagKey,
		Variant:   variant,
	}
	s.events = append(s.events, event)

	stats := s.getOrCreateVariantBucket(flagKey, variant)
	stats.exposures++
}

// RecordConversion registra un evento de conversión
func (s *Store) RecordConversion(userID, flagKey, variant string, value float64) {
	s.mu.Lock()
	defer s.mu.Unlock()

	event := flag.MetricEvent{
		ID:        uuid.New().String(),
		Timestamp: time.Now(),
		EventType: flag.MetricEventConversion,
		UserID:    userID,
		FlagKey:   flagKey,
		Variant:   variant,
		Value:     value,
	}
	s.events = append(s.events, event)

	stats := s.getOrCreateVariantBucket(flagKey, variant)
	stats.conversions++
}

// GetMetricSummary devuelve un resumen de métricas para un flag
func (s *Store) GetMetricSummary(flagKey string) *flag.MetricSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var totalExposures, totalConversions int64
	for _, stats := range s.buckets[flagKey] {
		totalExposures += stats.exposures
		totalConversions += stats.conversions
	}

	var rate float64
	if totalExposures > 0 {
		rate = float64(totalConversions) / float64(totalExposures) * 100
	}

	return &flag.MetricSummary{
		FlagKey:        flagKey,
		Exposures:      totalExposures,
		Conversions:    totalConversions,
		ConversionRate: rate,
		UpdatedAt:      time.Now(),
	}
}

// GetAllMetricSummaries devuelve resúmenes para todos los flags con métricas
func (s *Store) GetAllMetricSummaries() []*flag.MetricSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()

	summaries := make([]*flag.MetricSummary, 0, len(s.buckets))
	for flagKey := range s.buckets {
		var totalExposures, totalConversions int64
		for _, stats := range s.buckets[flagKey] {
			totalExposures += stats.exposures
			totalConversions += stats.conversions
		}
		var rate float64
		if totalExposures > 0 {
			rate = float64(totalConversions) / float64(totalExposures) * 100
		}
		summaries = append(summaries, &flag.MetricSummary{
			FlagKey:        flagKey,
			Exposures:      totalExposures,
			Conversions:    totalConversions,
			ConversionRate: rate,
			UpdatedAt:      time.Now(),
		})
	}
	return summaries
}

// GetExperimentResult calcula los resultados estadísticos de un experimento
func (s *Store) GetExperimentResult(flagKey string) *flag.ExperimentResult {
	s.mu.RLock()
	defer s.mu.RUnlock()

	variants, ok := s.buckets[flagKey]
	if !ok {
		return nil
	}

	control := variants["control"]
	treatment := variants["treatment"]

	if control == nil && treatment == nil {
		return nil
	}

	result := &flag.ExperimentResult{
		FlagKey:   flagKey,
		StartTime: time.Now().Add(-24 * time.Hour), // Placeholder - en V3 real vendría de metadata del flag
		Variants:  make([]flag.ExperimentVariant, 0),
	}

	// Control variant
	if control != nil {
		cr := 0.0
		if control.exposures > 0 {
			cr = float64(control.conversions) / float64(control.exposures) * 100
		}
		result.Variants = append(result.Variants, flag.ExperimentVariant{
			Name:            "control",
			Exposures:       control.exposures,
			Conversions:     control.conversions,
			ConversionRate: cr,
		})
		result.TotalExposures += control.exposures
		result.TotalConversions += control.conversions
	}

	// Treatment variant
	if treatment != nil {
		tr := 0.0
		if treatment.exposures > 0 {
			tr = float64(treatment.conversions) / float64(treatment.exposures) * 100
		}
		result.Variants = append(result.Variants, flag.ExperimentVariant{
			Name:            "treatment",
			Exposures:       treatment.exposures,
			Conversions:     treatment.conversions,
			ConversionRate:  tr,
		})
		result.TotalExposures += treatment.exposures
		result.TotalConversions += treatment.conversions
	}

	// Calcular uplift y significancia si tenemos ambas variantes
	if control != nil && treatment != nil && control.exposures > 0 && treatment.exposures > 0 {
		controlCR := float64(control.conversions) / float64(control.exposures)
		treatmentCR := float64(treatment.conversions) / float64(treatment.exposures)

		// Relative uplift
		if controlCR > 0 {
			result.RelativeUplift = ((treatmentCR - controlCR) / controlCR) * 100
		}

		// Z-test simplificado para dos proporciones
		pooled := float64(control.conversions+treatment.conversions) / float64(control.exposures+treatment.exposures)
		se := math.Sqrt(pooled * (1 - pooled) * (1/float64(control.exposures) + 1/float64(treatment.exposures)))
		if se > 0 {
			z := (treatmentCR - controlCR) / se
			result.PValue = 2 * (1 - normalCDF(math.Abs(z)))
		}

		// Statistical significance: p < 0.05
		result.StatisticalSig = result.PValue < 0.05

		// Determine winner
		if result.StatisticalSig {
			if treatmentCR > controlCR {
				result.Winner = "treatment"
			} else if controlCR > treatmentCR {
				result.Winner = "control"
			}
		}

		// Sample size check (mín. 100 por variante para resultados confiables)
		result.SampleSizeOK = control.exposures >= 100 && treatment.exposures >= 100
	}

	return result
}

// GetRecentEvents devuelve los últimos N eventos
func (s *Store) GetRecentEvents(limit int) []flag.MetricEvent {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if limit <= 0 {
		limit = 100
	}
	if limit > len(s.events) {
		limit = len(s.events)
	}

	events := make([]flag.MetricEvent, limit)
	copy(events, s.events[len(s.events)-limit:])
	return events
}

// Clear limpia todos los datos (útil para testing)
func (s *Store) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = make([]flag.MetricEvent, 0)
	s.buckets = make(map[string]map[string]*variantStats)
}

// GetFlagsWithMetrics devuelve las keys de flags que tienen métricas
func (s *Store) GetFlagsWithMetrics() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	keys := make([]string, 0, len(s.buckets))
	for k := range s.buckets {
		keys = append(keys, k)
	}
	return keys
}

// normalCDF aproxima la CDF de la distribución normal estándar
func normalCDF(x float64) float64 {
	// Aproximación de Abramowitz y Stegun
	a1 := 0.254829592
	a2 := -0.284496736
	a3 := 1.421413741
	a4 := -1.453152027
	a5 := 1.061405429
	p := 0.3275911

	sign := 1.0
	if x < 0 {
		sign = -1
	}
	x = math.Abs(x) / math.Sqrt(2)

	t := 1.0 / (1.0 + p*x)
	y := 1.0 - (((((a5*t+a4)*t)+a3)*t+a2)*t+a1)*t*math.Exp(-x*x)

	return 0.5 * (1.0 + sign*y)
}

// ValidateVariant valida que el variant sea válido
func ValidateVariant(variant string) error {
	switch variant {
	case "control", "treatment":
		return nil
	default:
		return fmt.Errorf("invalid variant %q: must be 'control' or 'treatment'", variant)
	}
}