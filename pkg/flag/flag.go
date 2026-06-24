// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package flag

import "time"

// SegRule define una regla de segmentación para un feature flag.
// Permite evaluar condiciones basadas en atributos del usuario.
type SegRule struct {
	Field    string      `json:"field"`
	Operator string      `json:"operator"`
	Value    interface{} `json:"value"`
}

// Flag representa un feature flag configurable
type Flag struct {
	Key               string    `json:"key"`
	Enabled           bool      `json:"enabled"`
	RolloutPercentage int       `json:"rolloutPercentage"` // 0-100
	// SegRules permite segmentar por atributos de usuario (ej. país, plan).
	// Si está vacío, se aplica el rollout porcentual.
	SegRules []SegRule `json:"segRules,omitempty"`
	// SegRulesMatch determina si el usuario debe cumplir todas o alguna regla.
	// "all" o "any". Por defecto "any".
	SegRulesMatch string `json:"segRulesMatch,omitempty"`
	// Salt permite sticky bucketing determinístico (V2 opt-in).
	// Si está vacío, se mantiene el comportamiento V1.
	Salt      string    `json:"salt,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// EvaluationRequest representa una solicitud de evaluación de un flag
type EvaluationRequest struct {
	UserID  string                 `json:"userId"`
	FlagKey string                 `json:"flagKey"`
	Context map[string]interface{} `json:"context,omitempty"`
}

// EvaluationResult representa el resultado de evaluar un flag
type EvaluationResult struct {
	Enabled bool   `json:"enabled"`
	Reason  string `json:"reason"` // ej: "flag_disabled", "rollout", "always_on", "targeted"
}

// ConfigSnapshot es un documento compilado con todas las reglas
// que el SDK descarga del servidor y usa para evaluación local sin red.
type ConfigSnapshot struct {
	Flags     []Flag    `json:"flags"`
	Generated time.Time `json:"generated"`
}

// --- V3: Métricas y Experimentación A/B ---

// MetricEventType representa el tipo de evento de métrica
type MetricEventType string

const (
	// MetricEventExposure indica que un usuario fue expuesto a una variante
	MetricEventExposure MetricEventType = "exposure"
	// MetricEventConversion indica que un usuario completó una conversión
	MetricEventConversion MetricEventType = "conversion"
)

// MetricEvent representa un evento de métricas para experiments A/B
type MetricEvent struct {
	ID        string          `json:"id"`
	Timestamp time.Time       `json:"timestamp"`
	EventType MetricEventType `json:"eventType"`
	UserID    string          `json:"userId"`
	FlagKey   string          `json:"flagKey"`
	Variant   string          `json:"variant"` // "control" o "treatment"
	Value     float64         `json:"value,omitempty"` // valor opcional para revenue/conversion events
}

// ExperimentVariant representa una variante en un experimento
type ExperimentVariant struct {
	Name            string  `json:"name"` // "control" o "treatment"
	Exposures       int64   `json:"exposures"`
	Conversions     int64   `json:"conversions"`
	ConversionRate  float64 `json:"conversionRate"`
}

// ExperimentResult representa los resultados de un experimento A/B
type ExperimentResult struct {
	FlagKey          string              `json:"flagKey"`
	StartTime        time.Time           `json:"startTime"`
	EndTime          time.Time           `json:"endTime,omitempty"`
	TotalExposures   int64               `json:"totalExposures"`
	TotalConversions int64               `json:"totalConversions"`
	Variants         []ExperimentVariant `json:"variants"`
	RelativeUplift   float64             `json:"relativeUplift"` // % de mejora vs control
	StatisticalSig   bool                `json:"statisticalSig"` // si tiene significancia estadística
	PValue           float64             `json:"pValue"`          // valor p (menor = más significativo)
	Winner           string              `json:"winner,omitempty"` // "control", "treatment", o ""
	SampleSizeOK     bool                `json:"sampleSizeOK"`    // si el sample size es suficiente
}

// MetricSummary es un resumen rápido de métricas para el dashboard
type MetricSummary struct {
	FlagKey        string    `json:"flagKey"`
	Exposures      int64     `json:"exposures"`
	Conversions    int64     `json:"conversions"`
	ConversionRate float64   `json:"conversionRate"`
	UpdatedAt      time.Time `json:"updatedAt"`
}