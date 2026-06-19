// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package rules

import (
	"hash/fnv"
	

	"github.com/sebas/flag-edge/pkg/flag"
)

// Evaluate determina si un flag está habilitado para un usuario específico
// Algoritmo:
// 1. Si flag.disabled → false
// 2. Si flag.RolloutPercentage == 100 → true
// 3. Si flag.RolloutPercentage == 0 → false
// 4. Si rollout intermedio:
//    - hash(userID) → valor uint32
//    - bucket = hash % 100 (valor 0-99)
//    - enabled = bucket < flag.RolloutPercentage
func Evaluate(f flag.Flag, req flag.EvaluationRequest) flag.EvaluationResult {
	// Caso 1: flag deshabilitado
	if !f.Enabled {
		return flag.EvaluationResult{
			Enabled: false,
			Reason:  "flag_disabled",
		}
	}

	// Caso 2: rollout 100% → siempre habilitado
	if f.RolloutPercentage == 100 {
		return flag.EvaluationResult{
			Enabled: true,
			Reason:  "always_on",
		}
	}

	// Caso 3: rollout 0% → nunca habilitado
	if f.RolloutPercentage == 0 {
		return flag.EvaluationResult{
			Enabled: false,
			Reason:  "rollout_zero",
		}
	}

	// Caso 4: rollout intermedio (0 < percentage < 100)
	// Hash determinístico del UserID
	h := fnv.New32a()
	h.Write([]byte(req.UserID))
	hashValue := h.Sum32()

	// Bucket 0-99
	bucket := int(hashValue) % 100

	// Comparar contra porcentaje
	if bucket < f.RolloutPercentage {
		return flag.EvaluationResult{
			Enabled: true,
			Reason:  "rollout",
		}
	}

	return flag.EvaluationResult{
		Enabled: false,
		Reason:  "rollout",
	}
}