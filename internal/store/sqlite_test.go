// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package store

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sebas/flag-edge/pkg/flag"
)

func newTestSQLite(t *testing.T) (*SQLite, func()) {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")

	s, err := NewSQLite(dbPath)
	if err != nil {
		t.Fatalf("NewSQLite failed: %v", err)
	}

	cleanup := func() {
		_ = s.Close()
		_ = os.RemoveAll(dir)
	}
	return s, cleanup
}

func TestSQLite_StoreCreateAndTenant(t *testing.T) {
	s, cleanup := newTestSQLite(t)
	defer cleanup()

	// Crear tenant
	err := s.CreateTenant(flag.Tenant{ID: "acme", Name: "ACME Corp", APIKey: "key-acme-123"})
	if err != nil {
		t.Fatalf("CreateTenant failed: %v", err)
	}

	// Recuperar tenant
	tenant, err := s.GetTenant("acme")
	if err != nil {
		t.Fatalf("GetTenant failed: %v", err)
	}
	if tenant.Name != "ACME Corp" {
		t.Errorf("expected name 'ACME Corp', got %q", tenant.Name)
	}

	// Buscar por API key
	byKey, err := s.GetTenantByAPIKey("key-acme-123")
	if err != nil {
		t.Fatalf("GetTenantByAPIKey failed: %v", err)
	}
	if byKey.ID != "acme" {
		t.Errorf("expected tenant id 'acme', got %q", byKey.ID)
	}

	// API key inválida
	_, err = s.GetTenantByAPIKey("wrong-key")
	if err == nil {
		t.Error("expected error for invalid API key")
	}
}

func TestSQLite_FlagCRUD(t *testing.T) {
	s, cleanup := newTestSQLite(t)
	defer cleanup()

	// Crear tenant primero (FK)
	_ = s.CreateTenant(flag.Tenant{ID: "t1", Name: "T1", APIKey: "k1"})

	// Create flag
	f := flag.Flag{
		Key:               "test-flag",
		TenantID:          "t1",
		Enabled:           true,
		RolloutPercentage: 50,
		Salt:              "mysalt",
		SegRules: []flag.SegRule{
			{Field: "country", Operator: "eq", Value: "US"},
		},
		SegRulesMatch: "all",
	}

	if err := s.CreateFlag(f); err != nil {
		t.Fatalf("CreateFlag failed: %v", err)
	}

	// GetFlag
	got, err := s.GetFlag("test-flag")
	if err != nil {
		t.Fatalf("GetFlag failed: %v", err)
	}
	if got.Key != "test-flag" || !got.Enabled || got.RolloutPercentage != 50 {
		t.Errorf("unexpected flag: %+v", got)
	}
	if got.TenantID != "t1" {
		t.Errorf("expected tenant 't1', got %q", got.TenantID)
	}
	if got.Salt != "mysalt" {
		t.Errorf("expected salt 'mysalt', got %q", got.Salt)
	}
	if len(got.SegRules) != 1 || got.SegRules[0].Field != "country" {
		t.Errorf("expected 1 SegRule with field 'country', got %+v", got.SegRules)
	}
	if got.SegRulesMatch != "all" {
		t.Errorf("expected segRulesMatch 'all', got %q", got.SegRulesMatch)
	}
	if got.CreatedAt.IsZero() || got.UpdatedAt.IsZero() {
		t.Error("expected non-zero timestamps")
	}
	if got.DeletedAt != nil {
		t.Error("expected nil DeletedAt for active flag")
	}

	// GetFlagByTenantAndKey
	got2, err := s.GetFlagByTenantAndKey("t1", "test-flag")
	if err != nil {
		t.Fatalf("GetFlagByTenantAndKey failed: %v", err)
	}
	if got2.Key != "test-flag" {
		t.Errorf("unexpected key: %q", got2.Key)
	}

	// GetFlagByTenantAndKey con tenant equivocado → not found
	_, err = s.GetFlagByTenantAndKey("other-tenant", "test-flag")
	if err == nil {
		t.Error("expected error for wrong tenant")
	}

	// Duplicate key (mismo tenant) → error
	err = s.CreateFlag(f)
	if err == nil {
		t.Error("expected error for duplicate flag key")
	}

	// UpdateFlag
	upd := flag.Flag{
		Key:               "test-flag",
		TenantID:          "t1",
		Enabled:           false,
		RolloutPercentage: 75,
	}
	if err := s.UpdateFlag(upd); err != nil {
		t.Fatalf("UpdateFlag failed: %v", err)
	}

	// Verify update
	got3, err := s.GetFlag("test-flag")
	if err != nil {
		t.Fatalf("GetFlag after update failed: %v", err)
	}
	if got3.Enabled {
		t.Error("expected enabled=false after update")
	}
	if got3.RolloutPercentage != 75 {
		t.Errorf("expected rollout=75, got %d", got3.RolloutPercentage)
	}

	// UpdateFlag not found
	missing := flag.Flag{Key: "nope", TenantID: "t1", Enabled: true}
	if err := s.UpdateFlag(missing); err == nil {
		t.Error("expected error for updating non-existent flag")
	}

	// ListFlags
	flags := s.ListFlags()
	if len(flags) != 1 {
		t.Fatalf("expected 1 flag, got %d", len(flags))
	}

	// ListFlagsByTenant
	flags = s.ListFlagsByTenant("t1")
	if len(flags) != 1 {
		t.Errorf("expected 1 flag for t1, got %d", len(flags))
	}
	flags = s.ListFlagsByTenant("other")
	if len(flags) != 0 {
		t.Errorf("expected 0 flags for wrong tenant, got %d", len(flags))
	}

	// DeleteFlag (soft delete)
	if err := s.DeleteFlag("test-flag"); err != nil {
		t.Fatalf("DeleteFlag failed: %v", err)
	}

	// Verificar que ya no aparece en list
	flags = s.ListFlags()
	if len(flags) != 0 {
		t.Errorf("expected 0 flags after delete, got %d", len(flags))
	}

	// GetFlag → not found (soft deleted)
	_, err = s.GetFlag("test-flag")
	if err == nil {
		t.Error("expected error for deleted flag")
	}

	// DeleteFlag not found
	if err := s.DeleteFlag("nope"); err == nil {
		t.Error("expected error for deleting non-existent flag")
	}
}

func TestSQLite_MultiTenantIsolation(t *testing.T) {
	s, cleanup := newTestSQLite(t)
	defer cleanup()

	_ = s.CreateTenant(flag.Tenant{ID: "a", Name: "A", APIKey: "ka"})
	_ = s.CreateTenant(flag.Tenant{ID: "b", Name: "B", APIKey: "kb"})

	// Cada tenant crea un flag con la misma key
	_ = s.CreateFlag(flag.Flag{Key: "shared", TenantID: "a", Enabled: true, RolloutPercentage: 50})
	_ = s.CreateFlag(flag.Flag{Key: "shared", TenantID: "b", Enabled: false, RolloutPercentage: 25})

	// ListFlags() lista de todos
	all := s.ListFlags()
	if len(all) != 2 {
		t.Fatalf("expected 2 flags total, got %d", len(all))
	}

	// Cada tenant solo ve el suyo
	aFlags := s.ListFlagsByTenant("a")
	if len(aFlags) != 1 || aFlags[0].Key != "shared" {
		t.Errorf("tenant a should see 1 flag 'shared', got %+v", aFlags)
	}
	if aFlags[0].Enabled != true {
		t.Error("tenant a flag should be enabled")
	}

	bFlags := s.ListFlagsByTenant("b")
	if len(bFlags) != 1 || bFlags[0].Key != "shared" {
		t.Errorf("tenant b should see 1 flag 'shared', got %+v", bFlags)
	}
	if bFlags[0].Enabled != false {
		t.Error("tenant b flag should be disabled")
	}

	// GetFlagByTenantAndKey aislamiento
	aFlag, err := s.GetFlagByTenantAndKey("a", "shared")
	if err != nil {
		t.Fatalf("get a/shared failed: %v", err)
	}
	if aFlag.Enabled != true {
		t.Error("a/shared should be enabled")
	}

	bFlag, err := s.GetFlagByTenantAndKey("b", "shared")
	if err != nil {
		t.Fatalf("get b/shared failed: %v", err)
	}
	if bFlag.Enabled != false {
		t.Error("b/shared should be disabled")
	}

	// Delete only affects one tenant
	_ = s.DeleteFlagByTenant("a", "shared")
	if len(s.ListFlagsByTenant("a")) != 0 {
		t.Error("tenant a flag should be deleted")
	}
	if len(s.ListFlagsByTenant("b")) != 1 {
		t.Error("tenant b flag should still exist")
	}
}

func TestSQLite_AuditLog(t *testing.T) {
	s, cleanup := newTestSQLite(t)
	defer cleanup()

	_ = s.CreateTenant(flag.Tenant{ID: "t1", Name: "T1", APIKey: "k1"})

	// Insertar entradas de audit
	_ = s.InsertAudit(flag.AuditEntry{
		TenantID: "t1",
		FlagKey:  "feature-x",
		Action:   "create",
		User:     "alice",
		Diff:     `{"new":{"enabled":true}}`,
	})
	_ = s.InsertAudit(flag.AuditEntry{
		TenantID: "t1",
		FlagKey:  "feature-x",
		Action:   "update",
		User:     "bob",
		Diff:     `{"rollout":{"old":50,"new":75}}`,
	})

	// ListAudit por tenant
	entries := s.ListAudit("t1", "", 100)
	if len(entries) != 2 {
		t.Fatalf("expected 2 audit entries, got %d", len(entries))
	}

	// Deberían estar ordenados descendiente por timestamp — el último insertado primero
	if entries[0].User != "bob" {
		t.Errorf("expected first entry to be bob's (latest), got %q", entries[0].User)
	}

	// ListAudit filtrado por flag key
	entries = s.ListAudit("t1", "feature-x", 100)
	if len(entries) != 2 {
		t.Errorf("expected 2 entries for feature-x, got %d", len(entries))
	}

	// ListAudit con flag key que no existe
	entries = s.ListAudit("t1", "nope", 100)
	if len(entries) != 0 {
		t.Errorf("expected 0 entries for 'nope', got %d", len(entries))
	}

	// ListAudit con tenant equivocado
	entries = s.ListAudit("other", "", 100)
	if len(entries) != 0 {
		t.Errorf("expected 0 entries for wrong tenant, got %d", len(entries))
	}
}

func TestSQLite_SetTenantNoOp(t *testing.T) {
	s, cleanup := newTestSQLite(t)
	defer cleanup()

	// SetTenant es no-op en SQLite, no debe paniquear
	s.SetTenant("anything")
}
