// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package sdk

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/sebas/flag-edge/internal/rules"
	"github.com/sebas/flag-edge/pkg/flag"
)

// Client representa un SDK cliente que se conecta a un servidor flag-edge.
// Mantiene un snapshot local de flags para evaluación sin red y sincroniza
// en background mediante polling.
type Client struct {
	baseURL    string
	flags      map[string]flag.Flag
	mu         sync.RWMutex
	interval   time.Duration
	httpClient *http.Client
}

// NewClient crea un nuevo cliente conectado al servidor en baseURL.
// El cliente arranca sin flags cacheadas; llamar a Poll() o StartPolling()
// para descargar la configuración.
func NewClient(baseURL string) *Client {
	return &Client{
		baseURL:  strings.TrimRight(baseURL, "/"),
		flags:    make(map[string]flag.Flag),
		interval: 5 * time.Second,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// SetPollInterval configura el intervalo entre polls (default: 5s)
func (c *Client) SetPollInterval(d time.Duration) {
	c.interval = d
}

// Poll descarga el snapshot actual de flags desde el servidor.
// Útil para una sincronización on-demand.
func (c *Client) Poll() error {
	resp, err := c.httpClient.Get(c.baseURL + "/config")
	if err != nil {
		return fmt.Errorf("failed to fetch config: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read response: %w", err)
	}

	var snapshot flag.ConfigSnapshot
	if err := json.Unmarshal(body, &snapshot); err != nil {
		return fmt.Errorf("failed to decode config: %w", err)
	}

	c.setFlags(snapshot.Flags)
	return nil
}

// StartPolling inicia el polling periódico en background.
// Devuelve un stop channel que al cerrarse detiene el polling.
func (c *Client) StartPolling() <-chan struct{} {
	stop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(c.interval)
		defer ticker.Stop()
		// Primer poll inmediato
		c.Poll()
		for {
			select {
			case <-ticker.C:
				c.Poll()
			case <-stop:
				return
			}
		}
	}()
	return stop
}

// StartPollingWithSSE intenta conectar vía SSE al endpoint /config/stream.
// Si falla, hace fallback a polling periódico.
// Devuelve un stop channel que al cerrarse detiene el polling/SSE.
func (c *Client) StartPollingWithSSE() <-chan struct{} {
	stop := make(chan struct{})
	go func() {
		// Intento de SSE
		sseStop := c.startSSE(stop)
		if sseStop != nil {
			// SSE conectado exitosamente
			return
		}
		// Fallback a polling
		ticker := time.NewTicker(c.interval)
		defer ticker.Stop()
		c.Poll()
		for {
			select {
			case <-ticker.C:
				c.Poll()
			case <-stop:
				return
			}
		}
	}()
	return stop
}

// startSSE intenta conectar vía SSE. Si falla retorna nil.
func (c *Client) startSSE(stop <-chan struct{}) <-chan struct{} {
	req, err := http.NewRequest(http.MethodGet, c.baseURL+"/config/stream", nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	go func() {
		defer resp.Body.Close()
		decoder := json.NewDecoder(resp.Body)
		for {
			select {
			case <-stop:
				return
			default:
			}
			var snapshot flag.ConfigSnapshot
			if err := decoder.Decode(&snapshot); err != nil {
				// Si falla la decodificación, salimos del SSE
				return
			}
			c.setFlags(snapshot.Flags)
		}
	}()
	return stop
}

// setFlags reemplaza el cache local de flags de forma segura
func (c *Client) setFlags(flags []flag.Flag) {
	c.mu.Lock()
	defer c.mu.Unlock()
	m := make(map[string]flag.Flag, len(flags))
	for _, f := range flags {
		m[f.Key] = f
	}
	c.flags = m
}

// GetFlag returns a flag from the local snapshot.
// Returns error if the flag is not cached (no Poll done or doesn't exist).
func (c *Client) GetFlag(key string) (flag.Flag, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	f, ok := c.flags[key]
	if !ok {
		return flag.Flag{}, fmt.Errorf("flag %q not found in local snapshot", key)
	}
	return f, nil
}

// Evaluate evalua un flag para un usuario usando el snapshot local (sin red).
// Si el flag no está en cache, devuelve error (no hace llamada de red).
func (c *Client) Evaluate(userID, flagKey string) (flag.EvaluationResult, error) {
	return c.EvaluateWithContext(userID, flagKey, nil)
}

// EvaluateWithContext evalua un flag con atributos de contexto (sin red).
// Permite segmentación avanzada basada en atributos de usuario.
func (c *Client) EvaluateWithContext(userID, flagKey string, ctx map[string]interface{}) (flag.EvaluationResult, error) {
	tf, err := c.GetFlag(flagKey)
	if err != nil {
		return flag.EvaluationResult{}, err
	}
	return rules.Evaluate(tf, flag.EvaluationRequest{
		UserID:  userID,
		FlagKey: flagKey,
		Context: ctx,
	}), nil
}

// Ready verifica si el cliente tiene flags en cache
func (c *Client) Ready() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.flags) > 0
}
