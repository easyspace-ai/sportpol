package positions

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

// Store is an in-memory position + risk config registry (replaceable with SQLite later).
type Store struct {
	mu       sync.RWMutex
	cfg      RiskConfig
	byID     map[string]*Position
	riskKeys map[string]struct{}

	persistPath  string
	persistMu    sync.Mutex
	persistTimer *time.Timer
}

func NewStore() *Store {
	return &Store{
		cfg:      DefaultRiskConfig(),
		byID:     make(map[string]*Position),
		riskKeys: make(map[string]struct{}),
	}
}

func (s *Store) RiskConfig() RiskConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

func (s *Store) SetRiskConfig(cfg RiskConfig) {
	s.mu.Lock()
	if cfg.DefaultStopTrailPct > 0 {
		s.cfg.DefaultStopTrailPct = cfg.DefaultStopTrailPct
	}
	if cfg.GlobalTakeProfitPct > 0 {
		s.cfg.GlobalTakeProfitPct = cfg.GlobalTakeProfitPct
	}
	if cfg.MinTickDebounceMs > 0 {
		s.cfg.MinTickDebounceMs = cfg.MinTickDebounceMs
	}
	s.mu.Unlock()
	s.schedulePersist()
}

// ReplaceRiskConfig overwrites the entire risk block (used by PATCH /risk/config).
func (s *Store) ReplaceRiskConfig(cfg RiskConfig) {
	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()
	s.schedulePersist()
}

// TryClaimRiskKey returns true the first time key is used (idempotent close triggers).
func (s *Store) TryClaimRiskKey(key string) bool {
	if key == "" {
		return false
	}
	s.mu.Lock()
	if _, ok := s.riskKeys[key]; ok {
		s.mu.Unlock()
		return false
	}
	s.riskKeys[key] = struct{}{}
	s.mu.Unlock()
	s.schedulePersist()
	return true
}

// ReleaseRiskKey clears a claimed key (e.g. after a failed sell so the next tick can retry).
func (s *Store) ReleaseRiskKey(key string) {
	if key == "" {
		return
	}
	s.mu.Lock()
	delete(s.riskKeys, key)
	s.mu.Unlock()
	s.schedulePersist()
}

func (s *Store) Upsert(p Position) *Position {
	s.mu.Lock()
	now := time.Now().UTC()
	if p.ID == "" {
		p.ID = randomID()
	}
	if existing, ok := s.byID[p.ID]; ok {
		p.CreatedAt = existing.CreatedAt
	} else {
		p.CreatedAt = now
	}
	if p.StopTrailPct <= 0 {
		p.StopTrailPct = s.cfg.DefaultStopTrailPct
	}
	p.UpdatedAt = now
	copy := p
	s.byID[p.ID] = &copy
	out := *s.byID[p.ID]
	s.mu.Unlock()
	s.schedulePersist()
	return &out
}

func (s *Store) Get(id string) (*Position, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.byID[id]
	if !ok {
		return nil, false
	}
	out := *p
	return &out, true
}

func (s *Store) List() []Position {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Position, 0, len(s.byID))
	for _, p := range s.byID {
		out = append(out, *p)
	}
	return out
}

// ListOpen returns positions in state open (effective holdings for global TP).
func (s *Store) ListOpen() []Position {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []Position
	for _, p := range s.byID {
		if p.State == StateOpen {
			out = append(out, *p)
		}
	}
	return out
}

func (s *Store) Update(id string, fn func(*Position)) (*Position, bool) {
	s.mu.Lock()
	p, ok := s.byID[id]
	if !ok {
		s.mu.Unlock()
		return nil, false
	}
	fn(p)
	p.UpdatedAt = time.Now().UTC()
	out := *p
	s.mu.Unlock()
	s.schedulePersist()
	return &out, true
}

func randomID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
