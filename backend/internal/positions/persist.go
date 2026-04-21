package positions

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

const schemaPositionsStateV1 = "positions-state-v1"

type diskPayload struct {
	Schema    string     `json:"schema"`
	Risk      RiskConfig `json:"risk"`
	Positions []Position `json:"positions"`
	RiskKeys  []string   `json:"riskKeys"`
}

// schedulePersist debounces writes to persistPath (if set).
func (s *Store) schedulePersist() {
	if s.persistPath == "" {
		return
	}
	s.persistMu.Lock()
	defer s.persistMu.Unlock()
	if s.persistTimer != nil {
		s.persistTimer.Stop()
	}
	s.persistTimer = time.AfterFunc(800*time.Millisecond, func() {
		if err := s.persistToFile(); err != nil {
			slog.Error("positions_persist", "path", s.persistPath, "err", err)
		}
	})
}

func (s *Store) persistToFile() error {
	if s.persistPath == "" {
		return nil
	}
	s.mu.RLock()
	payload := diskPayload{
		Schema:    schemaPositionsStateV1,
		Risk:      s.cfg,
		Positions: make([]Position, 0, len(s.byID)),
		RiskKeys:  make([]string, 0, len(s.riskKeys)),
	}
	for _, p := range s.byID {
		payload.Positions = append(payload.Positions, *p)
	}
	for k := range s.riskKeys {
		payload.RiskKeys = append(payload.RiskKeys, k)
	}
	s.mu.RUnlock()

	b, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.persistPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp := s.persistPath + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.persistPath)
}

// loadFromFile replaces store contents from persistPath. No-op if path empty or file missing.
func (s *Store) loadFromFile() error {
	if s.persistPath == "" {
		return nil
	}
	b, err := os.ReadFile(s.persistPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if len(b) == 0 {
		return nil
	}
	var payload diskPayload
	if err := json.Unmarshal(b, &payload); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if payload.Risk.DefaultStopTrailPct > 0 || payload.Risk.GlobalTakeProfitPct > 0 || payload.Risk.MinTickDebounceMs > 0 {
		s.cfg = payload.Risk
	}
	s.byID = make(map[string]*Position)
	for i := range payload.Positions {
		p := payload.Positions[i]
		copy := p
		s.byID[p.ID] = &copy
	}
	s.riskKeys = make(map[string]struct{})
	for _, k := range payload.RiskKeys {
		if k != "" {
			s.riskKeys[k] = struct{}{}
		}
	}
	return nil
}

// NewFileBackedStore creates a store and loads existing JSON from path (if present).
func NewFileBackedStore(path string) (*Store, error) {
	path = filepath.Clean(path)
	s := NewStore()
	s.persistPath = path
	if err := s.loadFromFile(); err != nil {
		return nil, err
	}
	return s, nil
}
