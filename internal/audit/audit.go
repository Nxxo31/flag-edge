// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

// Package audit provee registro de auditoría para mutaciones de flags (V4).
// Toda operación que crea, actualiza o elimina un flag debe generar
// una entrada de auditoría con el usuario (subjeto del JWT), el timestamp
// y un diff del cambio.
package audit

import (
	"encoding/json"
	"time"

	"github.com/sebas/flag-edge/pkg/flag"
)

// Logger es la interfaz mínima para persistir entradas de auditoría.
// Implementado directamente por *store.SQLite, al ser trivial.
type Logger interface {
	InsertAudit(entry flag.AuditEntry) error
}

// LoggerFunc adaptador de función para Logger.
type LoggerFunc func(entry flag.AuditEntry) error

// InsertAudit implementa Logger llamando a la función.
func (f LoggerFunc) InsertAudit(entry flag.AuditEntry) error {
	return f(entry)
}

// NoopLogger es un Logger que no hace nada — usar para tests o cuando
// el store no soporta auditoría (ej. Memory store).
type NoopLogger struct{}

// InsertAudit no hace nada.
func (NoopLogger) InsertAudit(entry flag.AuditEntry) error { return nil }

// diff genera una representación JSON del cambio between old y new.
// Si old es nil significa creación. Si new es nil significa borrado.
func diff(old, new *flag.Flag) string {
	type change struct {
		Old interface{} `json:"old,omitempty"`
		New interface{} `json:"new,omitempty"`
	}

	if old == nil {
		b, _ := json.Marshal(change{New: new})
		return string(b)
	}
	if new == nil {
		b, _ := json.Marshal(change{Old: old})
		return string(b)
	}

	// Diferencias campo a campo
	d := map[string]interface{}{}
	if old.Enabled != new.Enabled {
		d["enabled"] = change{Old: old.Enabled, New: new.Enabled}
	}
	if old.RolloutPercentage != new.RolloutPercentage {
		d["rolloutPercentage"] = change{Old: old.RolloutPercentage, New: new.RolloutPercentage}
	}
	if old.Salt != new.Salt {
		d["salt"] = change{Old: old.Salt, New: new.Salt}
	}
	if old.SegRulesMatch != new.SegRulesMatch {
		d["segRulesMatch"] = change{Old: old.SegRulesMatch, New: new.SegRulesMatch}
	}

	b, _ := json.Marshal(d)
	return string(b)
}

// LogCreate registra la creación de un flag.
func LogCreate(l Logger, tenantID, user, flagKey string, f *flag.Flag) {
	_ = l.InsertAudit(flag.AuditEntry{
		TenantID:  tenantID,
		FlagKey:   flagKey,
		Action:    "create",
		User:      user,
		Diff:      diff(nil, f),
		Timestamp: time.Now(),
	})
}

// LogUpdate registra la actualización de un flag.
func LogUpdate(l Logger, tenantID, user, flagKey string, old, new *flag.Flag) {
	_ = l.InsertAudit(flag.AuditEntry{
		TenantID:  tenantID,
		FlagKey:   flagKey,
		Action:    "update",
		User:      user,
		Diff:      diff(old, new),
		Timestamp: time.Now(),
	})
}

// LogDelete registra el borrado (soft) de un flag.
func LogDelete(l Logger, tenantID, user, flagKey string, old *flag.Flag) {
	_ = l.InsertAudit(flag.AuditEntry{
		TenantID:  tenantID,
		FlagKey:   flagKey,
		Action:    "delete",
		User:      user,
		Diff:      diff(old, nil),
		Timestamp: time.Now(),
	})
}
