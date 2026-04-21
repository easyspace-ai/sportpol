package accounts

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var (
	ErrNotFound   = errors.New("account not found")
	ErrInvalidKey = errors.New("invalid evm private key")
)

// schemaDerivedCredentialsV1 marks on-disk JSON aligned with derived-credentials layout.
const schemaDerivedCredentialsV1 = "derived-credentials-v1"

type filePayload struct {
	Schema    string   `json:"schema,omitempty"`
	DefaultID string   `json:"defaultId"`
	Accounts  []Record `json:"accounts"`
}

// FileStore persists accounts to a JSON file (mutex-protected).
type FileStore struct {
	path string
	mu   sync.Mutex
	p    filePayload
}

func NewFileStore(path string) (*FileStore, error) {
	path = filepath.Clean(path)
	s := &FileStore{path: path, p: filePayload{Accounts: []Record{}}}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *FileStore) load() error {
	b, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return s.saveUnlocked()
		}
		return err
	}
	if strings.TrimSpace(string(b)) == "" {
		return nil
	}
	if mp, ok, err := migrateLegacyPayload(b); err != nil {
		return err
	} else if ok {
		s.p = mp
		if err := s.repairDefault(); err != nil {
			return err
		}
		return s.saveUnlocked()
	}
	var p filePayload
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	if p.Accounts == nil {
		p.Accounts = []Record{}
	}
	s.p = p
	return s.repairDefault()
}

func (s *FileStore) saveUnlocked() error {
	s.p.Schema = schemaDerivedCredentialsV1
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.p, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *FileStore) repairDefault() error {
	if len(s.p.Accounts) == 0 {
		s.p.DefaultID = ""
		return nil
	}
	if s.p.DefaultID == "" {
		s.p.DefaultID = s.p.Accounts[0].ID
		return s.saveUnlocked()
	}
	found := false
	for _, a := range s.p.Accounts {
		if a.ID == s.p.DefaultID {
			found = true
			break
		}
	}
	if !found {
		s.p.DefaultID = s.p.Accounts[0].ID
		return s.saveUnlocked()
	}
	return nil
}

// Snapshot returns a copy of payload (for handlers).
func (s *FileStore) Snapshot() (defaultID string, accounts []Record) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Record, len(s.p.Accounts))
	copy(out, s.p.Accounts)
	return s.p.DefaultID, out
}

// Default returns the default account record for backend trading credentials.
func (s *FileStore) Default() (Record, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.p.Accounts {
		if a.ID == s.p.DefaultID {
			return a, true
		}
	}
	return Record{}, false
}

// OverlayConfig merges non-empty default account secrets into env-backed config.
func (s *FileStore) OverlayConfig(pk, apiKey, apiSecret, passphrase *string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var def *Record
	for i := range s.p.Accounts {
		if s.p.Accounts[i].ID == s.p.DefaultID {
			def = &s.p.Accounts[i]
			break
		}
	}
	if def == nil {
		return
	}
	if v := strings.TrimSpace(def.EVMPrivateKey); v != "" {
		*pk = v
	}
	if v := strings.TrimSpace(def.APIKey); v != "" {
		*apiKey = v
	}
	if v := strings.TrimSpace(def.APISecret); v != "" {
		*apiSecret = v
	}
	if v := strings.TrimSpace(def.Passphrase); v != "" {
		*passphrase = v
	}
}

// Add inserts a new account. First account becomes default.
func (s *FileStore) Add(r Record) (Record, error) {
	h := normalizeHexKey(r.EVMPrivateKey)
	if h == "" {
		return Record{}, ErrInvalidKey
	}
	eoa, err := DeriveEOA(h)
	if err != nil {
		return Record{}, ErrInvalidKey
	}
	r.EVMPrivateKey = h
	r.EOAAddress = eoa
	if r.ID == "" {
		r.ID = newID()
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.p.Accounts {
		if stringsEqual(x.EVMPrivateKey, r.EVMPrivateKey) {
			return Record{}, errors.New("duplicate account (same private key)")
		}
	}
	maxID := -1
	for _, x := range s.p.Accounts {
		if x.AccountID > maxID {
			maxID = x.AccountID
		}
	}
	r.AccountID = maxID + 1
	s.p.Accounts = append(s.p.Accounts, r)
	if s.p.DefaultID == "" {
		s.p.DefaultID = r.ID
	}
	if err := s.saveUnlocked(); err != nil {
		return Record{}, err
	}
	return r, nil
}

func stringsEqual(a, b string) bool {
	return normalizeHexKey(a) == normalizeHexKey(b)
}

// Remove deletes by id. Reassigns default if needed.
func (s *FileStore) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i := range s.p.Accounts {
		if s.p.Accounts[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ErrNotFound
	}
	s.p.Accounts = append(s.p.Accounts[:idx], s.p.Accounts[idx+1:]...)
	if s.p.DefaultID == id {
		if len(s.p.Accounts) > 0 {
			s.p.DefaultID = s.p.Accounts[0].ID
		} else {
			s.p.DefaultID = ""
		}
	}
	return s.saveUnlocked()
}

// SetDefault marks id as default.
func (s *FileStore) SetDefault(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for _, a := range s.p.Accounts {
		if a.ID == id {
			found = true
			break
		}
	}
	if !found {
		return ErrNotFound
	}
	s.p.DefaultID = id
	return s.saveUnlocked()
}

func newID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic("accounts: rand: " + err.Error())
	}
	return hex.EncodeToString(b)
}
