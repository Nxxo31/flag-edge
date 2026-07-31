// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package ws

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/sebas/flag-edge/pkg/flag"
)

// Hub manages WebSocket connections and broadcasts config updates.
// It follows the gorilla/websocket example pattern.
type Hub struct {
	// Registered connections.
	connections map[*connection]bool

	// Broadcast channel for config updates.
	broadcast chan flag.ConfigSnapshot

	// Register/unregister channels for connections.
	register   chan *connection
	unregister chan *connection

	mu sync.RWMutex
}

// NewHub creates a new hub instance.
func NewHub() *Hub {
	return &Hub{
		broadcast:   make(chan flag.ConfigSnapshot),
		register:    make(chan *connection),
		unregister:  make(chan *connection),
		connections: make(map[*connection]bool),
	}
}

// Notify sends a config snapshot to all connected WebSocket clients.
func (h *Hub) Notify(snapshot flag.ConfigSnapshot) {
	h.broadcast <- snapshot
}

// Run starts the hub's event loop.
func (h *Hub) Run() {
	for {
		select {
		case c := <-h.register:
			h.connections[c] = true
			log.Println("WebSocket client registered")

		case c := <-h.unregister:
			if _, ok := h.connections[c]; ok {
				delete(h.connections, c)
				close(c.send)
				log.Println("WebSocket client unregistered")
			}

		case message := <-h.broadcast:
			h.mu.RLock()
			for c := range h.connections {
				select {
				case c.send <- message:
				default:
					close(c.send)
					delete(h.connections, c)
				}
			}
			h.mu.RUnlock()
		}
	}
}

// connection represents a single WebSocket connection.
type connection struct {
	// The WebSocket connection.
	ws *websocket.Conn

	// Buffered channel of outbound messages.
	send chan flag.ConfigSnapshot

	// The hub.
	hub *Hub
}

// readPump pumps messages from the WebSocket connection to the hub.
// It handles ping/pong for keepalive.
func (c *connection) readPump() {
	defer func() {
		c.hub.unregister <- c
		c.ws.Close()
	}()

	// Enable read deadline to detect disconnections
	c.ws.SetReadLimit(512)
	c.ws.SetReadDeadline(time.Now().Add(60 * time.Second))
	c.ws.SetPongHandler(func(string) error { c.ws.SetReadDeadline(time.Now().Add(60 * time.Second)); return nil })

	for {
		var msg wsMessage
		err := c.ws.ReadJSON(&msg)
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("WebSocket error: %v", err)
			}
			break
		}

		// Handle client messages (ping, etc.)
		switch msg.Type {
		case "ping":
			// Respond with pong (handled automatically by websocket library)
			// We could send a custom response if needed
		}
	}
}

// writePump pumps messages from the hub to the WebSocket connection.
func (c *connection) writePump() {
	ticker := time.NewTicker(54 * time.Second) // Slightly less than read deadline
	defer func() {
		ticker.Stop()
		c.ws.Close()
	}()

	for {
		select {
		case message, ok := <-c.send:
			c.ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				// The hub closed the channel.
				c.ws.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			w, err := c.ws.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			json.NewEncoder(w).Encode(message)

			// Add queued messages to the current WebSocket message.
			n := len(c.send)
			for i := 0; i < n; i++ {
				w.Write([]byte{'\n'})
				json.NewEncoder(w).Encode(<-c.send)
			}

			if err := w.Close(); err != nil {
				return
			}
		case <-ticker.C:
			c.ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.ws.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// serveWs handles WebSocket requests from the peer.
func ServeWs(hub *Hub, w http.ResponseWriter, r *http.Request) {
	// Upgrade HTTP to WebSocket
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println(err)
		return
	}

	c := &connection{
		send: make(chan flag.ConfigSnapshot, 256),
		ws:   conn,
		hub:  hub,
	}

	// Allow time for client to setup
	c.hub.register <- c

	// Start the pumps
	go c.writePump()
	go c.readPump()
}

// upgrader for WebSocket connections.
var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	// Allow all origins for development - restrict in production
	CheckOrigin: func(r *http.Request) bool { return true },
}

// wsMessage defines the structure of WebSocket messages.
// We use JSON for consistency with existing code.
type wsMessage struct {
	Type string      `json:"type"`
	Data interface{} `json:"data,omitempty"`
}
