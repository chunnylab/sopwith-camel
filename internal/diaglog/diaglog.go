package diaglog

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	logFileName = "events.jsonl"
	maxLogBytes = 2 << 20 // 2 MiB
	maxStrLen   = 4000
)

// Entry represents a single recorded operation, error, or panic event.
type Entry struct {
	Timestamp  string `json:"timestamp"`
	Level      string `json:"level"` // "info", "warn", "error", "panic"
	Action     string `json:"action"`
	HarnessID  string `json:"harnessId,omitempty"`
	Command    string `json:"command,omitempty"`
	Status     string `json:"status,omitempty"`
	DurationMs int64  `json:"durationMs,omitempty"`
	Output     string `json:"output,omitempty"`
	Error      string `json:"error,omitempty"`
	Stack      string `json:"stack,omitempty"`
}

// Store persists diagnostic and crash events as JSON lines under Dir.
type Store struct {
	dir string
	mu  sync.Mutex
}

func NewStore(dir string) *Store {
	return &Store{dir: dir}
}

func (s *Store) Dir() string {
	return s.dir
}

func (s *Store) FilePath() string {
	return filepath.Join(s.dir, logFileName)
}

func trimStr(v string) string {
	v = strings.TrimSpace(v)
	if len(v) > maxStrLen {
		return v[:maxStrLen] + "...(truncated)"
	}
	return v
}

func (s *Store) Record(e Entry) {
	if s == nil || s.dir == "" {
		return
	}
	if e.Timestamp == "" {
		e.Timestamp = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if e.Level == "" {
		e.Level = "info"
	}
	e.Output = trimStr(e.Output)
	e.Error = trimStr(e.Error)
	e.Stack = trimStr(e.Stack)

	line, err := json.Marshal(e)
	if err != nil {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return
	}
	path := s.FilePath()
	if info, err := os.Stat(path); err == nil && info.Size() > maxLogBytes {
		_ = os.Rename(path, path+".1")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(line, '\n'))
}

// Recent returns up to limit newest entries, ordered newest first.
func (s *Store) Recent(limit int) ([]Entry, error) {
	if s == nil || s.dir == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 50
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	f, err := os.Open(s.FilePath())
	if os.IsNotExist(err) {
		return []Entry{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var all []Entry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var e Entry
		if json.Unmarshal([]byte(line), &e) == nil {
			all = append(all, e)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}

	if len(all) > limit {
		all = all[len(all)-limit:]
	}
	for i, j := 0, len(all)-1; i < j; i, j = i+1, j-1 {
		all[i], all[j] = all[j], all[i]
	}
	return all, nil
}

// ExportBundle builds a JSON diagnostic bundle suitable for bug reports.
func (s *Store) ExportBundle() ([]byte, error) {
	entries, err := s.Recent(200)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{
		"generatedAt": time.Now().UTC().Format(time.RFC3339),
		"os":          runtime.GOOS,
		"arch":        runtime.GOARCH,
		"logDir":      s.dir,
		"entries":     entries,
	}
	return json.MarshalIndent(payload, "", "  ")
}
