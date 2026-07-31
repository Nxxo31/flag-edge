// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package store

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/sebas/flag-edge/pkg/flag"
)

func TestMemoryStore_CRUD(t *testing.T) {
	store := NewMemory()

	// Test CreateFlag
	f1 := flag.Flag{
		Key:               "flag-1",
		Enabled:           true,
		RolloutPercentage: 50,
	}
	err := store.CreateFlag(f1)
	if err != nil {
		t.Fatalf("CreateFlag should succeed, got: %v", err)
	}

	// Test duplicate key
	err = store.CreateFlag(f1)
	if err == nil {
		t.Fatalf("CreateFlag with existing key should return error")
	}
	if !contains(err.Error(), "already exists") {
		t.Fatalf("Expected 'already exists' in error, got: %v", err)
	}

	// Test GetFlag
	fetched, err := store.GetFlag("flag-1")
	if err != nil {
		t.Fatalf("GetFlag should succeed, got: %v", err)
	}
	f1.UpdatedAt = fetched.UpdatedAt
	f1.CreatedAt = fetched.CreatedAt
	if !reflect.DeepEqual(f1, fetched) {
		t.Fatalf("GetFlag returned unexpected flag. Expected: %+v, Got: %+v", f1, fetched)
	}

	// Test GetFlag not found
	_, err = store.GetFlag("non-existent")
	if err == nil {
		t.Fatalf("GetFlag for non-existent key should return error")
	}
	if !contains(err.Error(), "not found") {
		t.Fatalf("Expected 'not found' in error, got: %v", err)
	}

	// Test UpdateFlag
	f2 := flag.Flag{
		Key:               "flag-1",
		Enabled:           false,
		RolloutPercentage: 75,
	}
	err = store.UpdateFlag(f2)
	if err != nil {
		t.Fatalf("UpdateFlag should succeed, got: %v", err)
	}

	fetched, err = store.GetFlag("flag-1")
	if err != nil {
		t.Fatalf("GetFlag after update should succeed, got: %v", err)
	}
	f2.UpdatedAt = fetched.UpdatedAt
	f2.CreatedAt = fetched.CreatedAt
	if fetched.Enabled != f2.Enabled {
		t.Fatalf("Expected Enabled %v, got %v", f2.Enabled, fetched.Enabled)
	}
	if fetched.RolloutPercentage != f2.RolloutPercentage {
		t.Fatalf("Expected RolloutPercentage %v, got %v", f2.RolloutPercentage, fetched.RolloutPercentage)
	}

	// Test UpdateFlag non-existent
	f3 := flag.Flag{Key: "non-existent"}
	err = store.UpdateFlag(f3)
	if err == nil {
		t.Fatalf("UpdateFlag for non-existent key should return error")
	}
	if !contains(err.Error(), "not found") {
		t.Fatalf("Expected 'not found' in error, got: %v", err)
	}

	// Test ListFlags
	f4 := flag.Flag{
		Key:               "flag-2",
		Enabled:           true,
		RolloutPercentage: 0,
	}
	err = store.CreateFlag(f4)
	if err != nil {
		t.Fatalf("Create second flag should succeed, got: %v", err)
	}

	flags := store.ListFlags()
	if len(flags) != 2 {
		t.Fatalf("Expected 2 flags, got %d", len(flags))
	}

	flagKeys := make(map[string]bool)
	for _, f := range flags {
		flagKeys[f.Key] = true
	}
	if !flagKeys["flag-1"] {
		t.Fatalf("flag-1 should be in list")
	}
	if !flagKeys["flag-2"] {
		t.Fatalf("flag-2 should be in list")
	}

	// Test DeleteFlag
	err = store.DeleteFlag("flag-1")
	if err != nil {
		t.Fatalf("DeleteFlag should succeed, got: %v", err)
	}

	_, err = store.GetFlag("flag-1")
	if err == nil {
		t.Fatalf("GetFlag after delete should return error")
	}

	// Test DeleteFlag non-existent
	err = store.DeleteFlag("non-existent")
	if err == nil {
		t.Fatalf("DeleteFlag for non-existent key should return error")
	}
	if !contains(err.Error(), "not found") {
		t.Fatalf("Expected 'not found' in error, got: %v", err)
	}

	flags = store.ListFlags()
	if len(flags) != 1 {
		t.Fatalf("Expected 1 flag after delete, got %d", len(flags))
	}

	// Delete remaining
	err = store.DeleteFlag("flag-2")
	if err != nil {
		t.Fatalf("DeleteFlag should succeed, got: %v", err)
	}

	flags = store.ListFlags()
	if len(flags) != 0 {
		t.Fatalf("Expected 0 flags, got %d", len(flags))
	}
}

func TestMemoryStore_ConcurrentAccess(t *testing.T) {
	store := NewMemory()
	done := make(chan bool, 10)

	for i := 0; i < 10; i++ {
		go func(id int) {
			f := flag.Flag{
				Key:               fmt.Sprintf("flag-%d", id),
				Enabled:           id%2 == 0,
				RolloutPercentage: id * 10,
			}
			if err := store.CreateFlag(f); err != nil {
				t.Errorf("CreateFlag failed for flag-%d: %v", id, err)
			}
			f.Enabled = !f.Enabled
			if err := store.UpdateFlag(f); err != nil {
				t.Errorf("UpdateFlag failed for flag-%d: %v", id, err)
			}
			done <- true
		}(i)
	}

	for i := 0; i < 10; i++ {
		<-done
	}

	for i := 0; i < 10; i++ {
		key := fmt.Sprintf("flag-%d", i)
		f, err := store.GetFlag(key)
		if err != nil {
			t.Errorf("flag-%s should exist, got: %v", key, err)
			continue
		}
		if f.Key != key {
			t.Errorf("expected key %s, got %s", key, f.Key)
		}
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && s[len(s)-len(substr):] == substr
}
