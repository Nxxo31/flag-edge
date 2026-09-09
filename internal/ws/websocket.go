// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package ws

import (
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/sebas/flag-edge/pkg/flag"
)

// WSMessage is the typed envelope for all WebSocket messages exchanged
// between the server and SDK clients. Every message has a `type` field
// identifying the event kind and a `payload` field carrying the data.
//
// Protocol (server → client):
//   - {type: "snapshot", payload: ConfigSnapshot}  — full config on connect
//   - {type: "update",   payload: ConfigSnapshot}  — broadcast after flag mutation
//   - {type: "pong",     payload: {}}               — reply to client ping
//
// Protocol (client → server):
//   - {type: "ping",     payload: {}}               — keepalive probe
//   - {type: "subscribe", payload: {}}              — (future) subscribe to subset
type WSMessage struct {
	Type    string      `json:"type"`
	Payload interface{} `json:"payload"`
}

// Message type constants.
const (
	MsgSnapshot  = "snapshot"
	MsgUpdate    = "update"
	MsgPing      = "ping"
	MsgPong      = "pong"
	MsgSubscribe = "subscribe"
)

// Hub manages WebSocket connections and broadcasts config updates.
// It follows the gorilla/websocket example pattern (register/unregister/broadcast).
type Hub struct {
	// Registered connections.
	connections map[*connection]bool

	// Broadcast channel for config updates (tagged "update").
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

// Notify sends a config snapshot to all connected WebSocket clients as
// an "update" message.
func (h *Hub) Notify(snapshot flag.ConfigSnapshot) {
	select {
	case h.broadcast <- snapshot:
	default:
		log.Println("WebSocket broadcast channel full, dropping update")
	}
}

// Run starts the hub's event loop. It must be started in a goroutine.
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
				case c.send <- WSMessage{Type: MsgUpdate, Payload: message}:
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

	// Buffered channel of outbound typed WSMessages.
	// The writePump is the sole writer to the socket; this channel is its
	// only source of messages, so there are no concurrent writes to ws.
	send chan WSMessage

	// The hub.
	hub *Hub
}

// readPump pumps messages from the WebSocket connection to the hub.
// It handles ping/pong for keepalive and detects disconnections via
// the read deadline.
func (c *connection) readPump() {
	defer func() {
		c.hub.unregister <- c
		c.ws.Close()
	}()

	c.ws.SetReadLimit(8192)
	c.ws.SetReadDeadline(time.Now().Add(70 * time.Second))
	c.ws.SetPongHandler(func(string) error {
		c.ws.SetReadDeadline(time.Now().Add(70 * time.Second))
		return nil
	})

	for {
		var msg WSMessage
		err := c.ws.ReadJSON(&msg)
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("WebSocket read error: %v", err)
			}
			break
		}

		switch msg.Type {
		case MsgPing:
			// Client-initiated ping — respond with pong. This is a direct
			// socket write, but readPump is the only goroutine writing
			// during the read loop; writePump only writes on c.send/ticker.
			// To avoid racing with writePump we route the pong through
			// the send channel instead of writing directly.
			select {
			case c.send <- WSMessage{Type: MsgPong, Payload: struct{}{}}:
			default:
				// send buffer full; skip pong
			}
		case MsgSubscribe:
			// Future: filter by flag keys. For now no-op — client receives all.
		}
	}
}

// writePump pumps messages from the hub to the WebSocket connection.
// It is the sole goroutine that writes to c.ws, guaranteeing no
// concurrent-write races on the websocket.Conn.
func (c *connection) writePump() {
	ticker := time.NewTicker(60 * time.Second) // Slightly less than the 70s read deadline
	defer func() {
		ticker.Stop()
		c.ws.Close()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			c.ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				// The hub closed the channel.
				_ = c.ws.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.ws.WriteJSON(msg); err != nil {
				log.Printf("WebSocket write failed: %v", err)
				return
			}

		case <-ticker.C:
			// Server-initiated ping to detect dead clients.
			c.ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.ws.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// FlagsFetcher returns the current config snapshot. Used by ServeWs to
// send the initial snapshot right after the WS handshake.
type FlagsFetcher interface {
	ListFlags() []flag.Flag
}

// ServeWs handles WebSocket requests from the peer on /ws/flags.
// It upgrades the HTTP connection, sends the initial config snapshot
// tagged as "snapshot", then streams incremental updates ("update")
// on flag mutations via the hub. fetcher provides the initial state.
//
// We pass the fetcher (the store) so the ws package does not import
// the store package (avoids an import cycle).
func ServeWs(hub *Hub, fetcher FlagsFetcher, w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println(err)
		return
	}

	c := &connection{
		send: make(chan WSMessage, 256),
		ws:   conn,
		hub:  hub,
	}

	// Register the connection so it receives broadcasts.
	c.hub.register <- c

	// Send the initial snapshot eagerly so the client doesn't need a
	// separate HTTP poll. We enqueue it on send *before* starting
	// writePump, guaranteeing writePump is the sole socket writer.
	// Tag it as "snapshot"; subsequent hub broadcasts are "update".
	flags := fetcher.ListFlags()
	snapshot := flag.ConfigSnapshot{Flags: flags, Generated: time.Now()}
	c.send <- WSMessage{Type: MsgSnapshot, Payload: snapshot}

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
