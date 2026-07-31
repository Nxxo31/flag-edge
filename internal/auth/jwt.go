// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package auth

import (
	"context"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Claims representa los claims del JWT (V4 multi-tenant).
type Claims struct {
	TenantID string `json:"tenant_id"`
	jwt.RegisteredClaims
}

// JWTSecret devuelve el secret para firmar/verificar JWTs.
// Se lee de FLAGEDGE_JWT_SECRET, con un valor por defecto en dev.
func JWTSecret() []byte {
	secret := os.Getenv("FLAGEDGE_JWT_SECRET")
	if secret == "" {
		secret = "dev-jwt-secret-flag-edge-2026" // No usar en producción
	}
	return []byte(secret)
}

// GenerateToken genera un JWT firmado con HMAC para un tenant específico.
func GenerateToken(tenantID string, ttl time.Duration) (string, time.Time, error) {
	expiresAt := time.Now().Add(ttl)

	claims := Claims{
		TenantID: tenantID,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Subject:   tenantID,
			Issuer:    "flag-edge",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(JWTSecret())
	if err != nil {
		return "", time.Time{}, err
	}

	return signed, expiresAt, nil
}

// ParseToken valida y parsea un JWT, devolviendo los claims.
func ParseToken(tokenStr string) (*Claims, error) {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, jwt.ErrSignatureInvalid
		}
		return JWTSecret(), nil
	})
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, jwt.ErrTokenMalformed
	}
	return claims, nil
}

// --- Middleware ---

// ctxKey es el tipo de clave para el context con el tenant extraído del JWT.
type ctxKey string

const (
	// TenantIDKey es la clave en context para el tenant_id extraído del JWT.
	TenantIDKey ctxKey = "tenant_id"
	// SubjectKey es la clave en context para el subject del JWT (usuario).
	SubjectKey ctxKey = "subject"
)

// JWTMiddleware valida el JWT en el header Authorization: Bearer <token>.
// Extrae tenant_id y subject y los pone en el context.
func JWTMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			http.Error(w, "unauthorized: missing Authorization header", http.StatusUnauthorized)
			return
		}

		if !strings.HasPrefix(authHeader, "Bearer ") {
			http.Error(w, "unauthorized: invalid Authorization header format", http.StatusUnauthorized)
			return
		}

		tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
		claims, err := ParseToken(tokenStr)
		if err != nil {
			http.Error(w, "unauthorized: invalid token", http.StatusUnauthorized)
			return
		}

		ctx := context.WithValue(r.Context(), TenantIDKey, claims.TenantID)
		ctx = context.WithValue(ctx, SubjectKey, claims.Subject)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// JWTOptionalMiddleware intenta parsear el JWT del header Authorization
// si está presente. Si no está o es inválido, pasa sin error (no bloquea).
// Útil para endpoints públicos (GET /flags) que opcionalmente pueden
// filtrar por tenant si llevan un token.
func JWTOptionalMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader != "" && strings.HasPrefix(authHeader, "Bearer ") {
			tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
			if claims, err := ParseToken(tokenStr); err == nil {
				ctx := context.WithValue(r.Context(), TenantIDKey, claims.TenantID)
				ctx = context.WithValue(ctx, SubjectKey, claims.Subject)
				r = r.WithContext(ctx)
			}
		}
		next.ServeHTTP(w, r)
	})
}

// TenantFromContext extrae el tenant_id del context (puesto por JWTMiddleware).
func TenantFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(TenantIDKey).(string); ok {
		return v
	}
	return ""
}

// SubjectFromContext extrae el subject del context (puesto por JWTMiddleware).
func SubjectFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(SubjectKey).(string); ok {
		return v
	}
	return "system"
}
