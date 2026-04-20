package store

import (
	"sync"
	"time"

	"github.com/GoPolymarket/polymarket-go-sdk/pkg/clob/clobtypes"
)

type OrderRecord struct {
	IdempotencyKey string                  `json:"idempotencyKey"`
	CreatedAt      time.Time               `json:"createdAt"`
	Request        map[string]any          `json:"request"`
	Response       *clobtypes.OrderResponse `json:"response,omitempty"`
	Error          string                  `json:"error,omitempty"`
}

type MemoryStore struct {
	mu     sync.RWMutex
	orders map[string]OrderRecord
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		orders: make(map[string]OrderRecord),
	}
}

func (s *MemoryStore) Save(key string, rec OrderRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.orders[key] = rec
}

func (s *MemoryStore) Get(key string) (OrderRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.orders[key]
	return v, ok
}
