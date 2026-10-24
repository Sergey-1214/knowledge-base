package ssehub

import (
	"sync"
	"uuid"

	"github.com/Sergey-1214/knowledge-base/ai-chat-service/internal/domain"
)

type SSEHub struct {
	mu          sync.Mutex
	subscribers map[uuid.UUID]map[chan domain.MessageEvent]struct{}
}

func NewSSEHub() *SSEHub {
	return &SSEHub{
		subscribers: make(map[uuid.UUID]map[chan domain.MessageEvent]struct{}),
	}
}

func (h *SSEHub) Subscribe(chatID uuid.UUID) (<-chan domain.MessageEvent, func()) {
	ch := make(chan domain.MessageEvent, 10)

	h.mu.Lock()
	if h.subscribers[chatID] == nil {
		h.subscribers[chatID] = make(map[chan domain.MessageEvent]struct{})
	}

	h.subscribers[chatID][ch] = struct{}{}
	h.mu.Unlock()

	cancel := func() {
		h.mu.Lock()
		defer h.mu.Unlock()

		if _, exists := h.subscribers[chatID][ch]; !exists {
			return
		}
		delete(h.subscribers[chatID], ch)
		if len(h.subscribers[chatID]) == 0 {
			delete(h.subscribers, chatID)
		}
		close(ch)
	}

	return ch, cancel
}

func (h *SSEHub) Publish(event domain.MessageEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()

	chatEvents := h.subscribers[event.ChatID]

	for ch := range chatEvents {
		select {
		case ch <- event:
		default:
		}
	}
}

func (h *SSEHub) DisconnectAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, subscribers := range h.subscribers {
		for ch := range subscribers {
			close(ch)
		}
	}
	h.subscribers = make(map[uuid.UUID]map[chan domain.MessageEvent]struct{})
}
