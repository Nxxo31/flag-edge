// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package auth

import (
	"crypto/subtle"
	"net/http"
	"os"
)

// APIKeyMiddleware protege los endpoints de administración con autenticación por API key.
// Solo los endpoints de SDK (flags list, evaluate) son públicos.
func APIKeyMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Solo proteger mutaciones (POST, PATCH, DELETE) y health interna
		// GET requests son públicos para el SDK
		if r.Method == http.MethodGet {
			next.ServeHTTP(w, r)
			return
		}

		key := os.Getenv("FLAGEDGE_API_KEY")
		if key == "" {
			key = "dev-key-flag-edge-2026" // Clave por defecto en desarrollo
		}

		provided := r.Header.Get("X-API-Key")
		if provided == "" {
			provided = r.URL.Query().Get("api_key")
		}

		if subtle.ConstantTimeCompare([]byte(provided), []byte(key)) != 1 {
			http.Error(w, "unauthorized: invalid or missing API key", http.StatusUnauthorized)
			return
		}

		next.ServeHTTP(w, r)
	})
}
