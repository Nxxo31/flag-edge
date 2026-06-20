// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package flag

import "time"

// Flag representa un feature flag configurable
type Flag struct {
	Key               string
	Enabled           bool
	RolloutPercentage int // 0-100
	UpdatedAt         time.Time
}

// EvaluationRequest representa una solicitud de evaluación de un flag
type EvaluationRequest struct {
	UserID  string
	FlagKey string
}

// EvaluationResult representa el resultado de evaluar un flag
type EvaluationResult struct {
	Enabled bool
	Reason  string // ej: "flag_disabled", "rollout", "always_on"
}

// ConfigSnapshot es un documento compilado con todas las reglas
// que el SDK descarga del servidor y usa para evaluación local sin red.
type ConfigSnapshot struct {
	Flags     []Flag    `json:"flags"`
	Generated time.Time `json:"generated"`
}
