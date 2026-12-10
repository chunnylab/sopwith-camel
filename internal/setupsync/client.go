package setupsync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DefaultServer is where the hosted Setup Sync service will live.
const DefaultServer = "https://sopwith.chunnylab.com/sync"

// Config is the local client state in ~/.sopwith-camel/setup-sync.json.
type Config struct {
	Server       string `json:"server"`
	LicenseKey   string `json:"licenseKey"`
	LastRevision int    `json:"lastRevision"`
}

func ConfigPath(home string) string {
	return filepath.Join(home, ".sopwith-camel", "setup-sync.json")
}

func LoadConfig(home string) (Config, error) {
	var c Config
	b, err := os.ReadFile(ConfigPath(home))
	if errors.Is(err, os.ErrNotExist) {
		return c, fmt.Errorf("not signed in: run 'sopwith-camel setup login <license-key>'")
	}
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(b, &c)
}

func SaveConfig(home string, c Config) error {
	p := ConfigPath(home)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(p, b)
}

type Client struct {
	cfg  Config
	http *http.Client
}

func NewClient(cfg Config) *Client {
	if cfg.Server == "" {
		cfg.Server = DefaultServer
	}
	return &Client{cfg: cfg, http: &http.Client{Timeout: 20 * time.Second}}
}

type apiError struct {
	Status  int
	Message string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("sync server: %s (HTTP %d)", e.Message, e.Status)
}

func (c *Client) do(ctx context.Context, method, path string, body any, hdr map[string]string, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.cfg.Server, "/")+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.LicenseKey)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach sync server %s: %w", c.cfg.Server, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(data, &e)
		if e.Error == "" {
			e.Error = strings.TrimSpace(string(data))
		}
		return &apiError{Status: resp.StatusCode, Message: e.Error}
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

type LicenseStatus struct {
	Active    bool      `json:"active"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func (c *Client) License(ctx context.Context) (LicenseStatus, error) {
	var st LicenseStatus
	return st, c.do(ctx, http.MethodGet, "/v1/license", nil, nil, &st)
}

func (c *Client) Pull(ctx context.Context) (StoredSnapshot, error) {
	var st StoredSnapshot
	return st, c.do(ctx, http.MethodGet, "/v1/snapshot", nil, nil, &st)
}

func (c *Client) Push(ctx context.Context, env Envelope, baseRevision int) (int, error) {
	var out struct {
		Revision int `json:"revision"`
	}
	err := c.do(ctx, http.MethodPut, "/v1/snapshot", env,
		map[string]string{"X-Base-Revision": fmt.Sprint(baseRevision)}, &out)
	return out.Revision, err
}

// IsConflict reports whether err means another machine pushed first.
func IsConflict(err error) bool {
	var ae *apiError
	return errors.As(err, &ae) && ae.Status == http.StatusConflict
}

// IsNotFound reports whether no snapshot exists yet on the server.
func IsNotFound(err error) bool {
	var ae *apiError
	return errors.As(err, &ae) && ae.Status == http.StatusNotFound
}
