// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package store

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"fmt"
	"time"

	_ "github.com/mattn/go-sqlite3" // CGO sqlite3 driver

	"github.com/sebas/flag-edge/pkg/flag"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// SQLite implementa Store con persistencia SQLite (V4).
type SQLite struct {
	db *sql.DB
}

// NewSQLite abre (o crea) la base de datos y ejecuta las migraciones embebidas.
func NewSQLite(dbPath string) (*SQLite, error) {
	// _journal_mode=WAL para mejor concurrencia; _busy_timeout para esperar locks.
	dsn := fmt.Sprintf("file:%s?_journal_mode=WAL&_busy_timeout=5000&_foreign_keys=on", dbPath)
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	// SQLite escribe mejor con un solo writer; SetMaxOpenConns(1) en el pool.
	db.SetMaxOpenConns(1)

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}

	s := &SQLite{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}

	return s, nil
}

// NewSQLiteFromDB permite inyectar un *sql.DB ya abierto (útil para tests).
// El caller es responsable de ejecutar las migraciones.
func NewSQLiteFromDB(db *sql.DB) (*SQLite, error) {
	s := &SQLite{db: db}
	if err := s.migrate(); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

// Close cierra la conexión a la base de datos.
func (s *SQLite) Close() error {
	return s.db.Close()
}

// migrate ejecuta los archivos SQL embebidos en orden.
func (s *SQLite) migrate() error {
	dir := "migrations"
	entries, err := migrationsFS.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read migrations dir: %w", err)
	}

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		// Solo ejecutar archivos .up.sql
		if len(name) < 7 || name[len(name)-7:] != ".up.sql" {
			continue
		}
		data, err := migrationsFS.ReadFile(dir + "/" + name)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}
		if _, err := s.db.Exec(string(data)); err != nil {
			return fmt.Errorf("exec migration %s: %w", name, err)
		}
	}

	return nil
}

// SetTenant es no-op en SQLite (el tenant_id viene en cada row).
func (s *SQLite) SetTenant(tenantID string) {
	// no-op
}

// CreateFlag inserta un nuevo flag.
func (s *SQLite) CreateFlag(f flag.Flag) error {
	segRulesJSON, err := marshalSegRules(f.SegRules)
	if err != nil {
		return err
	}

	tenantID := f.TenantID
	if tenantID == "" {
		tenantID = "default"
	}

	now := time.Now().UTC()
	if f.CreatedAt.IsZero() {
		f.CreatedAt = now
	}
	f.UpdatedAt = now

	_, err = s.db.ExecContext(context.Background(),
		`INSERT INTO flags (tenant_id, key, enabled, rollout_percentage, seg_rules, seg_rules_match, salt, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		tenantID, f.Key, f.Enabled, f.RolloutPercentage, segRulesJSON, f.SegRulesMatch, f.Salt, f.CreatedAt, f.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("create flag %q: %w", f.Key, err)
	}

	return nil
}

// UpdateFlag actualiza un flag existente (dentro del mismo tenant).
func (s *SQLite) UpdateFlag(f flag.Flag) error {
	segRulesJSON, err := marshalSegRules(f.SegRules)
	if err != nil {
		return err
	}

	tenantID := f.TenantID
	if tenantID == "" {
		tenantID = "default"
	}

	f.UpdatedAt = time.Now().UTC()

	res, err := s.db.ExecContext(context.Background(),
		`UPDATE flags
		 SET enabled = ?, rollout_percentage = ?, seg_rules = ?, seg_rules_match = ?, salt = ?, updated_at = ?
		 WHERE tenant_id = ? AND key = ? AND deleted_at IS NULL`,
		f.Enabled, f.RolloutPercentage, segRulesJSON, f.SegRulesMatch, f.Salt, f.UpdatedAt,
		tenantID, f.Key,
	)
	if err != nil {
		return fmt.Errorf("update flag %q: %w", f.Key, err)
	}

	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if rows == 0 {
		return fmt.Errorf("flag %q not found", f.Key)
	}

	return nil
}

// DeleteFlag realiza un soft-delete (marca deleted_at).
func (s *SQLite) DeleteFlag(key string) error {
	return s.DeleteFlagByTenant("", key)
}

// DeleteFlagByTenant soft-delete filtrando por tenant.
func (s *SQLite) DeleteFlagByTenant(tenantID, key string) error {
	now := time.Now().UTC()

	if tenantID == "" {
		// Borrar en cualquier tenant (compatibilidad)
		res, err := s.db.ExecContext(context.Background(),
			`UPDATE flags SET deleted_at = ?, updated_at = ? WHERE key = ? AND deleted_at IS NULL`,
			now, now, key,
		)
		if err != nil {
			return fmt.Errorf("delete flag %q: %w", key, err)
		}
		rows, _ := res.RowsAffected()
		if rows == 0 {
			return fmt.Errorf("flag %q not found", key)
		}
		return nil
	}

	res, err := s.db.ExecContext(context.Background(),
		`UPDATE flags SET deleted_at = ?, updated_at = ? WHERE tenant_id = ? AND key = ? AND deleted_at IS NULL`,
		now, now, tenantID, key,
	)
	if err != nil {
		return fmt.Errorf("delete flag %q: %w", key, err)
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("flag %q not found", key)
	}
	return nil
}

// GetFlag obtiene un flag activo por su key (busca en cualquier tenant).
func (s *SQLite) GetFlag(key string) (flag.Flag, error) {
	return s.GetFlagByTenantAndKey("", key)
}

// GetFlagByTenantAndKey recupera un flag activo filtrando por tenant.
func (s *SQLite) GetFlagByTenantAndKey(tenantID, key string) (flag.Flag, error) {
	var f flag.Flag
	var segRulesStr sql.NullString
	var segRulesMatch sql.NullString
	var salt sql.NullString
	var deletedAt sql.NullTime

	query := `SELECT id, tenant_id, key, enabled, rollout_percentage, seg_rules, seg_rules_match, salt, created_at, updated_at, deleted_at
		FROM flags WHERE key = ? AND deleted_at IS NULL`

	var row *sql.Row
	if tenantID != "" {
		query += ` AND tenant_id = ?`
		row = s.db.QueryRowContext(context.Background(), query, key, tenantID)
	} else {
		row = s.db.QueryRowContext(context.Background(), query, key)
	}

	err := row.Scan(
		&f.ID, &f.TenantID, &f.Key, &f.Enabled, &f.RolloutPercentage,
		&segRulesStr, &segRulesMatch, &salt,
		&f.CreatedAt, &f.UpdatedAt, &deletedAt,
	)
	if err == sql.ErrNoRows {
		return flag.Flag{}, fmt.Errorf("flag %q not found", key)
	}
	if err != nil {
		return flag.Flag{}, fmt.Errorf("get flag %q: %w", key, err)
	}

	if segRulesStr.Valid {
		f.SegRules, _ = unmarshalSegRules(segRulesStr.String)
	}
	if segRulesMatch.Valid {
		f.SegRulesMatch = segRulesMatch.String
	}
	if salt.Valid {
		f.Salt = salt.String
	}

	return f, nil
}

// ListFlags lista todos los flags activos (sin filtrar por tenant).
func (s *SQLite) ListFlags() []flag.Flag {
	return s.ListFlagsByTenant("")
}

// ListFlagsByTenant lista flags activos de un tenant. Si tenantID es "",
// lista de todos los tenants.
func (s *SQLite) ListFlagsByTenant(tenantID string) []flag.Flag {
	query := `SELECT id, tenant_id, key, enabled, rollout_percentage, seg_rules, seg_rules_match, salt, created_at, updated_at, deleted_at
		FROM flags WHERE deleted_at IS NULL`
	var rows *sql.Rows
	var err error

	if tenantID != "" {
		query += ` AND tenant_id = ?`
		rows, err = s.db.QueryContext(context.Background(), query, tenantID)
	} else {
		rows, err = s.db.QueryContext(context.Background(), query)
	}
	if err != nil {
		return []flag.Flag{}
	}
	defer rows.Close()

	var flags []flag.Flag
	for rows.Next() {
		var f flag.Flag
		var segRulesStr sql.NullString
		var segRulesMatch sql.NullString
		var salt sql.NullString
		var deletedAt sql.NullTime

		if err := rows.Scan(
			&f.ID, &f.TenantID, &f.Key, &f.Enabled, &f.RolloutPercentage,
			&segRulesStr, &segRulesMatch, &salt,
			&f.CreatedAt, &f.UpdatedAt, &deletedAt,
		); err != nil {
			continue
		}

		if segRulesStr.Valid {
			f.SegRules, _ = unmarshalSegRules(segRulesStr.String)
		}
		if segRulesMatch.Valid {
			f.SegRulesMatch = segRulesMatch.String
		}
		if salt.Valid {
			f.Salt = salt.String
		}

		flags = append(flags, f)
	}

	if flags == nil {
		flags = []flag.Flag{}
	}
	return flags
}

// --- Tenant management ---

// CreateTenant inserta un nuevo tenant.
func (s *SQLite) CreateTenant(t flag.Tenant) error {
	if t.CreatedAt.IsZero() {
		t.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(context.Background(),
		`INSERT INTO tenants (id, name, api_key, created_at) VALUES (?, ?, ?, ?)`,
		t.ID, t.Name, t.APIKey, t.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("create tenant %q: %w", t.ID, err)
	}
	return nil
}

// GetTenant recupera un tenant por su ID.
func (s *SQLite) GetTenant(id string) (flag.Tenant, error) {
	var t flag.Tenant
	err := s.db.QueryRowContext(context.Background(),
		`SELECT id, name, api_key, created_at FROM tenants WHERE id = ?`,
		id,
	).Scan(&t.ID, &t.Name, &t.APIKey, &t.CreatedAt)
	if err == sql.ErrNoRows {
		return flag.Tenant{}, fmt.Errorf("tenant %q not found", id)
	}
	if err != nil {
		return flag.Tenant{}, fmt.Errorf("get tenant %q: %w", id, err)
	}
	return t, nil
}

// GetTenantByAPIKey busca un tenant por su API key.
func (s *SQLite) GetTenantByAPIKey(apiKey string) (flag.Tenant, error) {
	var t flag.Tenant
	err := s.db.QueryRowContext(context.Background(),
		`SELECT id, name, api_key, created_at FROM tenants WHERE api_key = ?`,
		apiKey,
	).Scan(&t.ID, &t.Name, &t.APIKey, &t.CreatedAt)
	if err == sql.ErrNoRows {
		return flag.Tenant{}, fmt.Errorf("invalid api key")
	}
	if err != nil {
		return flag.Tenant{}, fmt.Errorf("get tenant by api key: %w", err)
	}
	return t, nil
}

// ListTenants lista todos los tenants.
func (s *SQLite) ListTenants() []flag.Tenant {
	rows, err := s.db.QueryContext(context.Background(),
		`SELECT id, name, api_key, created_at FROM tenants ORDER BY created_at`,
	)
	if err != nil {
		return []flag.Tenant{}
	}
	defer rows.Close()

	var tenants []flag.Tenant
	for rows.Next() {
		var t flag.Tenant
		if err := rows.Scan(&t.ID, &t.Name, &t.APIKey, &t.CreatedAt); err != nil {
			continue
		}
		tenants = append(tenants, t)
	}

	if tenants == nil {
		tenants = []flag.Tenant{}
	}
	return tenants
}

// --- Audit log ---

// InsertAudit registra una entrada de auditoría.
func (s *SQLite) InsertAudit(entry flag.AuditEntry) error {
	tenantID := entry.TenantID
	if tenantID == "" {
		tenantID = "default"
	}
	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now().UTC()
	}

	_, err := s.db.ExecContext(context.Background(),
		`INSERT INTO audit_log (tenant_id, flag_key, action, user, diff, timestamp)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		tenantID, entry.FlagKey, entry.Action, entry.User, entry.Diff, entry.Timestamp,
	)
	if err != nil {
		return fmt.Errorf("insert audit: %w", err)
	}
	return nil
}

// ListAudit recupera entradas de auditoría, opcionalmente filtradas por tenant y/o flag key.
func (s *SQLite) ListAudit(tenantID, flagKey string, limit int) []flag.AuditEntry {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}

	query := `SELECT id, tenant_id, flag_key, action, user, diff, timestamp FROM audit_log WHERE 1=1`
	var args []interface{}

	if tenantID != "" {
		query += ` AND tenant_id = ?`
		args = append(args, tenantID)
	}
	if flagKey != "" {
		query += ` AND flag_key = ?`
		args = append(args, flagKey)
	}
	query += ` ORDER BY timestamp DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.db.QueryContext(context.Background(), query, args...)
	if err != nil {
		return []flag.AuditEntry{}
	}
	defer rows.Close()

	var entries []flag.AuditEntry
	for rows.Next() {
		var e flag.AuditEntry
		if err := rows.Scan(&e.ID, &e.TenantID, &e.FlagKey, &e.Action, &e.User, &e.Diff, &e.Timestamp); err != nil {
			continue
		}
		entries = append(entries, e)
	}

	if entries == nil {
		entries = []flag.AuditEntry{}
	}
	return entries
}

// --- Helpers para serialización ---

func marshalSegRules(rules []flag.SegRule) ([]byte, error) {
	if rules == nil || len(rules) == 0 {
		return nil, nil
	}
	return json.Marshal(rules)
}

func unmarshalSegRules(data string) ([]flag.SegRule, error) {
	if data == "" || data == "null" {
		return nil, nil
	}
	var rules []flag.SegRule
	if err := json.Unmarshal([]byte(data), &rules); err != nil {
		return nil, err
	}
	return rules, nil
}
