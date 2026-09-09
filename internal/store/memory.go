// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package store

import (
	"fmt"
	"sync"
	"time"

	"github.com/sebas/flag-edge/pkg/flag"
)

// Store interface para abstracción de almacenamiento (V4 multi-tenant).
// Los métodos que reciben tenantID filtran por ese tenant. Un tenantID vacío
// en ListFlags/GetFlag lo trata el caller como "/" (tenant por defecto).
type Store interface {
	CreateFlag(f flag.Flag) error
	UpdateFlag(f flag.Flag) error
	// DeleteFlag realiza un soft-delete. Implementaciones que soportan
	// soft-delete (SQLite) marcan deleted_at; las que no (Memory) borran.
	DeleteFlag(key string) error
	GetFlag(key string) (flag.Flag, error)
	// GetFlagByTenantAndKey recupera un flag dentro del contexto de un tenant.
	GetFlagByTenantAndKey(tenantID, key string) (flag.Flag, error)
	ListFlags() []flag.Flag
	// ListFlagsByTenant lista flags de un tenant específico (no borrados).
	ListFlagsByTenant(tenantID string) []flag.Flag
	// SetTenant en memoria: asocia flags creados de aquí en adelante al tenant.
	// En SQLite se ignora (se lee directamente del row).
	SetTenant(tenantID string)
}

// Memory implementa almacenamiento en memoria para flags
type Memory struct {
	mu       sync.RWMutex
	flags    map[string]flag.Flag
	tenantID string // tenant activo para este store in-memory (V4)
}

// NewMemory crea una nueva instancia de almacenamiento en memoria
func NewMemory() *Memory {
	return &Memory{
		flags: make(map[string]flag.Flag),
	}
}

// SetTenant establece el tenant activo (V4, in-memory)
func (s *Memory) SetTenant(tenantID string) {
	s.mu.Lock()
	s.tenantID = tenantID
	s.mu.Unlock()
}

// CreateFlag crea un nuevo flag en el store
func (s *Memory) CreateFlag(f flag.Flag) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.flags[f.Key]; exists {
		return fmt.Errorf("flag %q already exists", f.Key)
	}

	if f.TenantID == "" {
		f.TenantID = s.tenantID
	}
	f.UpdatedAt = time.Now()
	if f.CreatedAt.IsZero() {
		f.CreatedAt = f.UpdatedAt
	}
	s.flags[f.Key] = f
	return nil
}

// UpdateFlag actualiza un flag existente
func (s *Memory) UpdateFlag(f flag.Flag) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	existing, exists := s.flags[f.Key]
	if !exists {
		return fmt.Errorf("flag %q not found", f.Key)
	}

	// Preservar metadatos
	f.ID = existing.ID
	f.TenantID = existing.TenantID
	f.CreatedAt = existing.CreatedAt
	f.DeletedAt = existing.DeletedAt
	f.UpdatedAt = time.Now()
	s.flags[f.Key] = f
	return nil
}

// DeleteFlag elimina un flag por su key (soft delete simulado en memoria)
func (s *Memory) DeleteFlag(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	f, exists := s.flags[key]
	if !exists {
		return fmt.Errorf("flag %q not found", key)
	}

	// Soft-delete: marcar como borrado
	now := time.Now()
	f.DeletedAt = &now
	f.UpdatedAt = now
	s.flags[key] = f
	return nil
}

// GetFlag obtiene un flag por su key (solo activos)
func (s *Memory) GetFlag(key string) (flag.Flag, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	f, exists := s.flags[key]
	if !exists || f.DeletedAt != nil {
		return flag.Flag{}, fmt.Errorf("flag %q not found", key)
	}

	return f, nil
}

// GetFlagByTenantAndKey recupera un flag por tenant y key (V4)
func (s *Memory) GetFlagByTenantAndKey(tenantID, key string) (flag.Flag, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	f, exists := s.flags[key]
	if !exists || f.DeletedAt != nil {
		return flag.Flag{}, fmt.Errorf("flag %q not found", key)
	}
	if tenantID != "" && f.TenantID != tenantID {
		return flag.Flag{}, fmt.Errorf("flag %q not found", key)
	}
	return f, nil
}

// ListFlags obtiene todos los flags (solo activos)
func (s *Memory) ListFlags() []flag.Flag {
	s.mu.RLock()
	defer s.mu.RUnlock()

	flags := make([]flag.Flag, 0, len(s.flags))
	for _, f := range s.flags {
		if f.DeletedAt == nil {
			flags = append(flags, f)
		}
	}

	return flags
}

// ListFlagsByTenant lista todos los flags de un tenant (solo activos)
func (s *Memory) ListFlagsByTenant(tenantID string) []flag.Flag {
	s.mu.RLock()
	defer s.mu.RUnlock()

	flags := make([]flag.Flag, 0, len(s.flags))
	for _, f := range s.flags {
		if f.DeletedAt != nil {
			continue
		}
		if tenantID != "" && f.TenantID != tenantID {
			continue
		}
		flags = append(flags, f)
	}

	return flags
}
