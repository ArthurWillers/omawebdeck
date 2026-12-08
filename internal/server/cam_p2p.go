package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

type camPeer struct {
	id   string
	role string // "sender" or "receiver"
	conn *websocket.Conn
	send chan []byte
}

type camSignal struct {
	Type      string          `json:"type"`
	From      string          `json:"from,omitempty"`
	Target    string          `json:"target,omitempty"`
	SDP       json.RawMessage `json:"sdp,omitempty"`
	Candidate json.RawMessage `json:"candidate,omitempty"`
	MirrorH   bool            `json:"mirror_h,omitempty"`
	FlipV     bool            `json:"flip_v,omitempty"`
	Rotate    int             `json:"rotate,omitempty"`
}

type camHub struct {
	mu            sync.Mutex
	seq           atomic.Uint64
	sender        *camPeer
	receivers     map[string]*camPeer
	lastTransform *camSignal
	onChange      func(senderLive bool, receivers int)
}

func newCamHub(onChange func(senderLive bool, receivers int)) *camHub {
	return &camHub{
		receivers: make(map[string]*camPeer),
		onChange:  onChange,
	}
}

func (h *camHub) status() (bool, int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.sender != nil, len(h.receivers)
}

func (h *camHub) notifyStatus() {
	if h.onChange == nil {
		return
	}
	live, count := h.status()
	h.onChange(live, count)
}

func (h *camHub) sendJSON(p *camPeer, v any) {
	if p == nil {
		return
	}
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	select {
	case p.send <- b:
	default:
	}
}

func (s *Server) handleCamWS(w http.ResponseWriter, r *http.Request) {
	role := r.URL.Query().Get("role")
	if role != "sender" && role != "receiver" {
		http.Error(w, "role must be sender or receiver", http.StatusBadRequest)
		return
	}
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	conn.SetReadLimit(64 << 10)
	dev := deviceFromCtx(r)
	s.audit.Log(dev.ID, extractIP(r.RemoteAddr), "cam_ws_connect", role, true)

	id := fmt.Sprintf("%s_%d", role, s.camHub.seq.Add(1))
	peer := &camPeer{
		id:   id,
		role: role,
		conn: conn,
		send: make(chan []byte, 64),
	}

	// Register peer
	s.camHub.mu.Lock()
	if role == "sender" {
		if s.camHub.sender != nil {
			_ = s.camHub.sender.conn.Close()
		}
		s.camHub.sender = peer
		// Tell sender about every already-connected receiver so it immediately sends offers
		for rxID := range s.camHub.receivers {
			s.camHub.sendJSON(peer, camSignal{Type: "receiver_ready", From: rxID})
		}
	} else {
		s.camHub.receivers[id] = peer
		if s.camHub.lastTransform != nil {
			s.camHub.sendJSON(peer, *s.camHub.lastTransform)
		}
		if s.camHub.sender != nil {
			s.camHub.sendJSON(s.camHub.sender, camSignal{Type: "receiver_ready", From: id})
		}
	}
	s.camHub.mu.Unlock()
	s.camHub.notifyStatus()
	log.Printf("[cam-p2p] %s connected (%s)", role, id)

	defer func() {
		s.camHub.mu.Lock()
		if role == "sender" {
			if s.camHub.sender == peer {
				s.camHub.sender = nil
				for _, rx := range s.camHub.receivers {
					s.camHub.sendJSON(rx, camSignal{Type: "sender_stopped"})
				}
			}
		} else {
			delete(s.camHub.receivers, id)
			if s.camHub.sender != nil {
				s.camHub.sendJSON(s.camHub.sender, camSignal{Type: "receiver_left", From: id})
			}
		}
		s.camHub.mu.Unlock()
		close(peer.send)
		_ = conn.Close()
		s.camHub.notifyStatus()
		log.Printf("[cam-p2p] %s disconnected (%s)", role, id)
	}()

	// Writer goroutine
	go func() {
		for msg := range peer.send {
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		}
	}()

	// Reader loop: forward signaling messages between sender and receivers
	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var sig camSignal
		if err := json.Unmarshal(raw, &sig); err != nil {
			continue
		}
		sig.From = id

		s.camHub.mu.Lock()
		switch sig.Type {
		case "offer", "ice":
			if role == "sender" {
				if rx, ok := s.camHub.receivers[sig.Target]; ok {
					s.camHub.sendJSON(rx, sig)
				}
			} else if s.camHub.sender != nil {
				s.camHub.sendJSON(s.camHub.sender, sig)
			}
		case "answer":
			if role == "receiver" && s.camHub.sender != nil {
				s.camHub.sendJSON(s.camHub.sender, sig)
			}
		case "transform":
			if role == "sender" {
				if sig.Rotate != 0 && sig.Rotate != 90 && sig.Rotate != 180 && sig.Rotate != 270 {
					continue
				}
				cp := sig
				s.camHub.lastTransform = &cp
				for _, rx := range s.camHub.receivers {
					s.camHub.sendJSON(rx, sig)
				}
			}
		}
		s.camHub.mu.Unlock()
	}
}
