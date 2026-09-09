// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package audit

import (
	"testing"

	"github.com/sebas/flag-edge/pkg/flag"
)

func TestNoopLogger_InsertAudit(t *testing.T) {
	l := NoopLogger{}
	err := l.InsertAudit(flag.AuditEntry{
		TenantID: "t1",
		FlagKey:  "x",
		Action:   "create",
		User:     "alice",
	})
	if err != nil {
		t.Errorf("NoopLogger should never return error, got: %v", err)
	}
}

func TestLoggerFunc(t *testing.T) {
	called := false
	l := LoggerFunc(func(entry flag.AuditEntry) error {
		called = true
		if entry.FlagKey != "test" {
			t.Errorf("expected flagKey 'test', got %q", entry.FlagKey)
		}
		return nil
	})

	_ = l.InsertAudit(flag.AuditEntry{FlagKey: "test"})
	if !called {
		t.Error("LoggerFunc was not called")
	}
}

// captureLogger almacena las entradas para aserciones en tests.
type captureLogger struct {
	entries []flag.AuditEntry
}

func (c *captureLogger) InsertAudit(entry flag.AuditEntry) error {
	c.entries = append(c.entries, entry)
	return nil
}

func TestLogCreate(t *testing.T) {
	l := &captureLogger{}
	f := &flag.Flag{Key: "new-flag", Enabled: true}
	LogCreate(l, "t1", "alice", "new-flag", f)

	if len(l.entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(l.entries))
	}
	e := l.entries[0]
	if e.Action != "create" {
		t.Errorf("expected action 'create', got %q", e.Action)
	}
	if e.User != "alice" {
		t.Errorf("expected user 'alice', got %q", e.User)
	}
	if e.FlagKey != "new-flag" {
		t.Errorf("expected flagKey 'new-flag', got %q", e.FlagKey)
	}
	if e.TenantID != "t1" {
		t.Errorf("expected tenant 't1', got %q", e.TenantID)
	}
	if e.Diff == "" {
		t.Error("expected non-empty diff for create")
	}
	if e.Timestamp.IsZero() {
		t.Error("expected non-zero timestamp")
	}
}

func TestLogUpdate(t *testing.T) {
	l := &captureLogger{}
	old := &flag.Flag{Key: "f1", Enabled: false, RolloutPercentage: 50}
	new := &flag.Flag{Key: "f1", Enabled: true, RolloutPercentage: 75}
	LogUpdate(l, "t1", "bob", "f1", old, new)

	if len(l.entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(l.entries))
	}
	if l.entries[0].Action != "update" {
		t.Errorf("expected action 'update', got %q", l.entries[0].Action)
	}
}

func TestLogDelete(t *testing.T) {
	l := &captureLogger{}
	old := &flag.Flag{Key: "del-me", Enabled: true}
	LogDelete(l, "t2", "carol", "del-me", old)

	if len(l.entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(l.entries))
	}
	if l.entries[0].Action != "delete" {
		t.Errorf("expected action 'delete', got %q", l.entries[0].Action)
	}
	if l.entries[0].User != "carol" {
		t.Errorf("expected user 'carol', got %q", l.entries[0].User)
	}
}

func TestDiff_Create(t *testing.T) {
	// diff(nil, new) → represents creation
	f := &flag.Flag{Key: "x", Enabled: true}
	result := diff(nil, f)
	if result == "" {
		t.Error("expected non-empty diff for create")
	}
}

func TestDiff_Delete(t *testing.T) {
	// diff(old, nil) → represents deletion
	f := &flag.Flag{Key: "x", Enabled: true}
	result := diff(f, nil)
	if result == "" {
		t.Error("expected non-empty diff for delete")
	}
}

func TestDiff_NoChanges(t *testing.T) {
	// diff(old, new) where old == new → almost empty diff
	f := &flag.Flag{Key: "x", Enabled: true, RolloutPercentage: 50, Salt: "s", SegRulesMatch: "any"}
	result := diff(f, f)
	// Un objeto vacio marshaliza a "{}"
	if result != "{}" {
		t.Errorf("expected '{}' for identical flags, got %s", result)
	}
}

func TestDiff_WithChanges(t *testing.T) {
	old := &flag.Flag{Key: "x", Enabled: false, RolloutPercentage: 25, Salt: "old", SegRulesMatch: "any"}
	new := &flag.Flag{Key: "x", Enabled: true, RolloutPercentage: 50, Salt: "new", SegRulesMatch: "all"}
	result := diff(old, new)
	if result == "" || result == "{}" {
		t.Errorf("expected non-empty diff with changes, got %q", result)
	}
}
