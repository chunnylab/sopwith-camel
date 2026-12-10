package setupsync

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxBlobBytes = 256 << 10

// License is stored server-side by hash only; the plaintext key is shown once.
type License struct {
	Hash      string    `json:"hash"`
	ExpiresAt time.Time `json:"expiresAt"`
	Note      string    `json:"note,omitempty"`
}

type StoredSnapshot struct {
	Revision  int       `json:"revision"`
	UpdatedAt time.Time `json:"updatedAt"`
	Envelope  Envelope  `json:"envelope"`
}

// Store keeps licenses and opaque encrypted blobs on disk. It never sees
// plaintext snapshots.
type Store struct {
	dir string
	mu  sync.Mutex
	now func() time.Time
}

func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "blobs"), 0o700); err != nil {
		return nil, err
	}
	return &Store{dir: dir, now: time.Now}, nil
}

func HashKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func (s *Store) licensesPath() string { return filepath.Join(s.dir, "licenses.json") }

func (s *Store) loadLicenses() ([]License, error) {
	b, err := os.ReadFile(s.licensesPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []License
	return out, json.Unmarshal(b, &out)
}

// IssueLicense creates a new license key valid for the given duration.
func (s *Store) IssueLicense(d time.Duration, note string) (string, License, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw := make([]byte, 20)
	if _, err := rand.Read(raw); err != nil {
		return "", License{}, err
	}
	key := "sc_" + hex.EncodeToString(raw)
	lic := License{Hash: HashKey(key), ExpiresAt: s.now().Add(d).UTC(), Note: note}
	lics, err := s.loadLicenses()
	if err != nil {
		return "", License{}, err
	}
	b, err := json.MarshalIndent(append(lics, lic), "", "  ")
	if err != nil {
		return "", License{}, err
	}
	return key, lic, writeFileAtomic(s.licensesPath(), b)
}

func (s *Store) Lookup(key string) (License, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	lics, err := s.loadLicenses()
	if err != nil {
		return License{}, false, err
	}
	h := HashKey(key)
	for _, l := range lics {
		if subtle.ConstantTimeCompare([]byte(l.Hash), []byte(h)) == 1 {
			return l, true, nil
		}
	}
	return License{}, false, nil
}

var errConflict = errors.New("revision conflict")

func (s *Store) blobPath(hash string) string { return filepath.Join(s.dir, "blobs", hash+".json") }

func (s *Store) Get(hash string) (StoredSnapshot, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.getLocked(hash)
}

func (s *Store) getLocked(hash string) (StoredSnapshot, bool, error) {
	b, err := os.ReadFile(s.blobPath(hash))
	if errors.Is(err, os.ErrNotExist) {
		return StoredSnapshot{}, false, nil
	}
	if err != nil {
		return StoredSnapshot{}, false, err
	}
	var st StoredSnapshot
	return st, true, json.Unmarshal(b, &st)
}

// Put stores env if baseRevision matches the current revision, so two
// machines cannot silently overwrite each other.
func (s *Store) Put(hash string, env Envelope, baseRevision int) (StoredSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, _, err := s.getLocked(hash)
	if err != nil {
		return StoredSnapshot{}, err
	}
	if cur.Revision != baseRevision {
		return cur, errConflict
	}
	next := StoredSnapshot{Revision: cur.Revision + 1, UpdatedAt: s.now().UTC(), Envelope: env}
	b, err := json.Marshal(next)
	if err != nil {
		return StoredSnapshot{}, err
	}
	return next, writeFileAtomic(s.blobPath(hash), b)
}

func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Handler serves the Setup Sync API:
//
//	GET /v1/license   license status
//	GET /v1/snapshot  latest encrypted snapshot (404 if none)
//	PUT /v1/snapshot  store snapshot; requires X-Base-Revision header
func (s *Store) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/license", s.auth(func(w http.ResponseWriter, r *http.Request, lic License) {
		writeJSON(w, http.StatusOK, map[string]any{"active": true, "expiresAt": lic.ExpiresAt})
	}))
	mux.HandleFunc("/v1/snapshot", s.auth(s.handleSnapshot))
	return mux
}

func (s *Store) auth(next func(http.ResponseWriter, *http.Request, License)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if key == "" || key == r.Header.Get("Authorization") {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "missing license key"})
			return
		}
		lic, ok, err := s.Lookup(key)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "license lookup failed"})
			return
		}
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid license key"})
			return
		}
		if !lic.ExpiresAt.After(s.now()) {
			writeJSON(w, http.StatusPaymentRequired, map[string]string{"error": "license expired on " + lic.ExpiresAt.Format("2006-01-02")})
			return
		}
		next(w, r, lic)
	}
}

func (s *Store) handleSnapshot(w http.ResponseWriter, r *http.Request, lic License) {
	switch r.Method {
	case http.MethodGet:
		st, found, err := s.Get(lic.Hash)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "read failed"})
			return
		}
		if !found {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "no snapshot stored yet"})
			return
		}
		writeJSON(w, http.StatusOK, st)
	case http.MethodPut:
		base, err := strconv.Atoi(r.Header.Get("X-Base-Revision"))
		if err != nil || base < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "X-Base-Revision header required"})
			return
		}
		var env Envelope
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBlobBytes)).Decode(&env); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid envelope: " + err.Error()})
			return
		}
		if env.Version != envelopeVersion || env.Cipher == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not a valid encrypted snapshot"})
			return
		}
		st, err := s.Put(lic.Hash, env, base)
		if errors.Is(err, errConflict) {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "another machine pushed first; pull before pushing", "revision": st.Revision})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "write failed"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"revision": st.Revision, "updatedAt": st.UpdatedAt})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
