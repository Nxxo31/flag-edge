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

// Memory implementa almacenamiento en memoria para flags
type Memory struct {
	mu    sync.RWMutex
	flags map[string]flag.Flag
}

// NewMemory crea una nueva instancia de almacenamiento en memoria
func NewMemory() *Memory {
	return &Memory{
		flags: make(map[string]flag.Flag),
	}
}

// CreateFlag crea un nuevo flag en el store
func (s *Memory) CreateFlag(f flag.Flag) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.flags[f.Key]; exists {
		return fmt.Errorf("flag %q already exists", f.Key)
	}

	f.UpdatedAt = time.Now()
	s.flags[f.Key] = f
	return nil
}

// UpdateFlag actualiza un flag existente
func (s *Memory) UpdateFlag(f flag.Flag) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.flags[f.Key]; !exists {
		return fmt.Errorf("flag %q not found", f.Key)
	}

	f.UpdatedAt = time.Now()
	s.flags[f.Key] = f
	return nil
}

// DeleteFlag elimina un flag por su key
func (s *Memory) DeleteFlag(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.flags[key]; !exists {
		return fmt.Errorf("flag %q not found", key)
	}

	delete(s.flags, key)
	return nil
}

// GetFlag obtiene un flag por su key
func (s *Memory) GetFlag(key string) (flag.Flag, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	f, exists := s.flags[key]
	if !exists {
		return flag.Flag{}, fmt.Errorf("flag %q not found", key)
	}

	return f, nil
}

// ListFlags obtiene todos los flags
func (s *Memory) ListFlags() []flag.Flag {
	s.mu.RLock()
	defer s.mu.RUnlock()

	flags := make([]flag.Flag, 0, len(s.flags))
	for _, f := range s.flags {
		flags = append(flags, f)
	}

	return flags
}

// Store interface para abstracción de almacenamiento
type Store interface {
	CreateFlag(f flag.Flag) error
	UpdateFlag(f flag.Flag) error
	DeleteFlag(key string) error
	GetFlag(key string) (flag.Flag, error)
	ListFlags() []flag.Flag
}
