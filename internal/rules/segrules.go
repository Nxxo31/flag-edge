// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package rules

import (
	"fmt"
	"strings"

	"github.com/sebas/flag-edge/pkg/flag"
)

// EvaluateRules evalúa una lista de SegRules contra un contexto.
// match puede ser "all" o "any". Si es vacío, por defecto es "any".
func EvaluateRules(ctx map[string]interface{}, rules []flag.SegRule, match string) bool {
	if len(rules) == 0 {
		return true
	}
	if match == "" {
		match = "any"
	}

	if match == "all" {
		for _, rule := range rules {
			ctxValue, ok := ctx[rule.Field]
			if !ok || !evaluateSingleRule(ctxValue, rule) {
				return false
			}
		}
		return true
	}

	if match == "any" {
		for _, rule := range rules {
			ctxValue, ok := ctx[rule.Field]
			if !ok {
				continue
			}
			if evaluateSingleRule(ctxValue, rule) {
				return true
			}
		}
		return false
	}

	return false
}

// evaluateSingleRule evalúa una única regla de segmentación.
func evaluateSingleRule(ctxValue interface{}, rule flag.SegRule) bool {
	switch rule.Operator {
	case "eq":
		return fmt.Sprintf("%v", ctxValue) == fmt.Sprintf("%v", rule.Value)
	case "ne":
		return fmt.Sprintf("%v", ctxValue) != fmt.Sprintf("%v", rule.Value)
	case "gt":
		a, aok := toFloat64(ctxValue)
		b, bok := toFloat64(rule.Value)
		if !aok || !bok {
			return false
		}
		return a > b
	case "lt":
		a, aok := toFloat64(ctxValue)
		b, bok := toFloat64(rule.Value)
		if !aok || !bok {
			return false
		}
		return a < b
	case "gte":
		a, aok := toFloat64(ctxValue)
		b, bok := toFloat64(rule.Value)
		if !aok || !bok {
			return false
		}
		return a >= b
	case "lte":
		a, aok := toFloat64(ctxValue)
		b, bok := toFloat64(rule.Value)
		if !aok || !bok {
			return false
		}
		return a <= b
	case "contains":
		s, ok1 := ctxValue.(string)
		substr, ok2 := rule.Value.(string)
		if !ok1 || !ok2 {
			return false
		}
		return strings.Contains(s, substr)
	case "startsWith":
		s, ok1 := ctxValue.(string)
		prefix, ok2 := rule.Value.(string)
		if !ok1 || !ok2 {
			return false
		}
		return strings.HasPrefix(s, prefix)
	case "in":
		arr, ok := rule.Value.([]interface{})
		if !ok {
			return false
		}
		for _, item := range arr {
			if fmt.Sprintf("%v", ctxValue) == fmt.Sprintf("%v", item) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

// toFloat64 convierte un valor numérico de interfaz a float64.
func toFloat64(v interface{}) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case float32:
		return float64(n), true
	default:
		return 0, false
	}
}
