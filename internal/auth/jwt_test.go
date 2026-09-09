// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestJWT_GenerateAndParse(t *testing.T) {
	token, expiresAt, err := GenerateToken("acme", 1*time.Hour)
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}
	if token == "" {
		t.Fatal("expected non-empty token")
	}
	if expiresAt.IsZero() {
		t.Fatal("expected non-zero expiresAt")
	}

	// Parse token
	claims, err := ParseToken(token)
	if err != nil {
		t.Fatalf("ParseToken failed: %v", err)
	}
	if claims.TenantID != "acme" {
		t.Errorf("expected tenant 'acme', got %q", claims.TenantID)
	}
	if claims.Subject != "acme" {
		t.Errorf("expected subject 'acme', got %q", claims.Subject)
	}
	if claims.Issuer != "flag-edge" {
		t.Errorf("expected issuer 'flag-edge', got %q", claims.Issuer)
	}
}

func TestJWT_ExpiredToken(t *testing.T) {
	// Generar token expirado (TTL negativo)
	token, _, err := GenerateToken("acme", -1*time.Second)
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}

	_, err = ParseToken(token)
	if err == nil {
		t.Error("expected error for expired token")
	}
}

func TestJWT_InvalidToken(t *testing.T) {
	// Token totalmente inválido
	_, err := ParseToken("not.a.valid.jwt")
	if err == nil {
		t.Error("expected error for invalid token string")
	}

	// Token con firma correcta pero alterado
	token, _, _ := GenerateToken("acme", 1*time.Hour)
	tampered := token[:len(token)-5] + "XXXXX"
	_, err = ParseToken(tampered)
	if err == nil {
		t.Error("expected error for tampered token")
	}
}

func TestJWT_Middleware_Valid(t *testing.T) {
	token, _, _ := GenerateToken("my-tenant", 1*time.Hour)

	called := false
	h := JWTMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		tenantID := TenantFromContext(r.Context())
		if tenantID != "my-tenant" {
			t.Errorf("expected tenant 'my-tenant', got %q", tenantID)
		}
		subject := SubjectFromContext(r.Context())
		if subject != "my-tenant" {
			t.Errorf("expected subject 'my-tenant', got %q", subject)
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/flags", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if !called {
		t.Error("handler was not called")
	}
	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestJWT_Middleware_MissingHeader(t *testing.T) {
	h := JWTMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called without auth")
	}))

	req := httptest.NewRequest(http.MethodGet, "/flags", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

func TestJWT_Middleware_InvalidFormat(t *testing.T) {
	h := JWTMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called with bad auth format")
	}))

	req := httptest.NewRequest(http.MethodGet, "/flags", nil)
	req.Header.Set("Authorization", "Basic xyz")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

func TestJWT_Middleware_InvalidToken(t *testing.T) {
	h := JWTMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called with invalid token")
	}))

	req := httptest.NewRequest(http.MethodGet, "/flags", nil)
	req.Header.Set("Authorization", "Bearer invalid-token-string")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

func TestTenantFromContext_Empty(t *testing.T) {
	// Context sin tenant → string vacío
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	tenantID := TenantFromContext(req.Context())
	if tenantID != "" {
		t.Errorf("expected empty tenant, got %q", tenantID)
	}
	subject := SubjectFromContext(req.Context())
	if subject != "system" {
		t.Errorf("expected 'system', got %q", subject)
	}
}
