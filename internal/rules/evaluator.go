// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package rules

import (
	"hash/fnv"

	"github.com/sebas/flag-edge/pkg/flag"
)

// Evaluate determina si un flag está habilitado para un usuario específico
// Algoritmo V2:
//  1. Si flag.disabled → false
//  2. Si SegRules presentes: evaluar según reglas. Si match → true (targeted), si no → false.
//  3. Si SegRules vacíos, continuar con lógica V1 (rollout porcentual).
//     Para V2 sticky bucketing, si Salt está seteado se usa hash(userID + flagKey + Salt).
func Evaluate(f flag.Flag, req flag.EvaluationRequest) flag.EvaluationResult {
	// Caso 1: flag deshabilitado globalmente
	if !f.Enabled {
		return flag.EvaluationResult{Enabled: false, Reason: "flag_disabled"}
	}

	// Caso 2: segmentación avanzada (V2)
	if len(f.SegRules) > 0 {
		// Si no se envió contexto, tratamos como mapa vacío
		ctx := req.Context
		if ctx == nil {
			ctx = make(map[string]interface{})
		}
		matched := EvaluateRules(ctx, f.SegRules, f.SegRulesMatch)
		if matched {
			return flag.EvaluationResult{Enabled: true, Reason: "targeted"}
		}
		// Si no cumple las reglas, se deshabilita para dicho usuario
		return flag.EvaluationResult{Enabled: false, Reason: "targeted"}
	}

	// Caso 3: rollout porcentual (compatible V1)
	if f.RolloutPercentage == 100 {
		return flag.EvaluationResult{Enabled: true, Reason: "always_on"}
	}
	if f.RolloutPercentage == 0 {
		return flag.EvaluationResult{Enabled: false, Reason: "rollout_zero"}
	}

	// Hash determinístico del UserID (V1) o sticky bucketing (V2 con Salt)
	h := fnv.New32a()
	if f.Salt != "" {
		// Sticky bucketing determinístico por flag
		h.Write([]byte(req.UserID + f.Key + f.Salt))
	} else {
		// Comportamiento V1
		h.Write([]byte(req.UserID))
	}
	hashValue := h.Sum32()

	// Bucket 0-99
	bucket := int(hashValue) % 100

	// Comparar contra porcentaje
	if bucket < f.RolloutPercentage {
		return flag.EvaluationResult{Enabled: true, Reason: "rollout"}
	}
	return flag.EvaluationResult{Enabled: false, Reason: "rollout"}
}
