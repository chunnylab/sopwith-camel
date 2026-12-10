package backup

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

var validSnapshotID = regexp.MustCompile(`^[a-zA-Z0-9_-]{4,80}$`)

type Snapshot struct {
	ID         string      `json:"id"`
	TargetPath string      `json:"targetPath"`
	CreatedAt  time.Time   `json:"createdAt"`
	Existed    bool        `json:"existed"`
	Perm       os.FileMode `json:"perm"`
}

type Store struct {
	rootDir string
}

func NewStore(rootDir string) *Store {
	return &Store{rootDir: rootDir}
}

func (s *Store) Save(targetPath string) (*Snapshot, error) {
	if targetPath == "" {
		return nil, errors.New("backup target path is empty")
	}
	if err := os.MkdirAll(s.rootDir, 0o700); err != nil {
		return nil, fmt.Errorf("create backup directory: %w", err)
	}

	id, err := generateID()
	if err != nil {
		return nil, err
	}

	snap := &Snapshot{
		ID:         id,
		TargetPath: targetPath,
		CreatedAt:  time.Now().UTC(),
		Perm:       0o600,
	}

	info, err := os.Stat(targetPath)
	if err == nil {
		data, readErr := os.ReadFile(targetPath)
		if readErr != nil {
			return nil, fmt.Errorf("read backup source %s: %w", targetPath, readErr)
		}
		snap.Existed = true
		snap.Perm = info.Mode().Perm()
		if err := WriteFileAtomic(filepath.Join(s.rootDir, id+".bak"), data, 0o600); err != nil {
			return nil, fmt.Errorf("write backup payload: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("stat backup source %s: %w", targetPath, err)
	}

	meta, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal backup metadata: %w", err)
	}
	if err := WriteFileAtomic(filepath.Join(s.rootDir, id+".json"), meta, 0o600); err != nil {
		return nil, fmt.Errorf("write backup metadata: %w", err)
	}

	return snap, nil
}

func (s *Store) List() ([]Snapshot, error) {
	entries, err := os.ReadDir(s.rootDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Snapshot{}, nil
		}
		return nil, fmt.Errorf("read backup directory: %w", err)
	}

	out := make([]Snapshot, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.rootDir, entry.Name()))
		if err != nil {
			continue
		}
		var snap Snapshot
		if err := json.Unmarshal(data, &snap); err != nil {
			continue
		}
		out = append(out, snap)
	}

	slices.SortFunc(out, func(a, b Snapshot) int {
		return b.CreatedAt.Compare(a.CreatedAt)
	})
	return out, nil
}

func (s *Store) Restore(id string) error {
	if !validSnapshotID.MatchString(id) {
		return fmt.Errorf("invalid snapshot id %q", id)
	}

	metaPath := filepath.Join(s.rootDir, id+".json")
	metaBytes, err := os.ReadFile(metaPath)
	if err != nil {
		return fmt.Errorf("read snapshot %q: %w", id, err)
	}

	var snap Snapshot
	if err := json.Unmarshal(metaBytes, &snap); err != nil {
		return fmt.Errorf("parse snapshot %q: %w", id, err)
	}

	if !snap.Existed {
		if err := os.Remove(snap.TargetPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove created file %s: %w", snap.TargetPath, err)
		}
		return nil
	}

	payload, err := os.ReadFile(filepath.Join(s.rootDir, id+".bak"))
	if err != nil {
		return fmt.Errorf("read snapshot payload %q: %w", id, err)
	}
	perm := snap.Perm
	if perm == 0 {
		perm = 0o600
	}
	if err := WriteFileAtomic(snap.TargetPath, payload, perm); err != nil {
		return fmt.Errorf("restore file %s: %w", snap.TargetPath, err)
	}
	return nil
}

func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create parent directory %s: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".sopwith-camel-*")
	if err != nil {
		return fmt.Errorf("create temp file in %s: %w", dir, err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("rename temp file to %s: %w", path, err)
	}
	cleanup = false
	return nil
}

func generateID() (string, error) {
	var buf [4]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("generate snapshot id: %w", err)
	}
	return fmt.Sprintf("%s_%s", time.Now().UTC().Format("20060102T150405"), hex.EncodeToString(buf[:])), nil
}
