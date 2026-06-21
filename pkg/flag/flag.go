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
