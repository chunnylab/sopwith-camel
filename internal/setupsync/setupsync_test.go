package setupsync

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sopwith-camel/sopwith-camel/internal/configpatch"
	"github.com/sopwith-camel/sopwith-camel/internal/doctor"
	"github.com/sopwith-camel/sopwith-camel/internal/installer"
	"github.com/sopwith-camel/sopwith-camel/internal/syncer"
)

func init() { kdfIterations = 1000 }

func TestEncryptRoundTripAndWrongPassphrase(t *testing.T) {
	env, err := Encrypt([]byte(`{"hello":"world"}`), "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(env.Cipher, "hello") {
		t.Fatal("ciphertext leaks plaintext")
	}
	got, err := Decrypt(env, "correct horse")
	if err != nil || string(got) != `{"hello":"world"}` {
		t.Fatalf("round trip failed: %q %v", got, err)
	}
	if _, err := Decrypt(env, "wrong"); err != ErrBadPassphrase {
		t.Fatalf("want ErrBadPassphrase, got %v", err)
	}
	env2, _ := Encrypt([]byte("x"), "p")
	if env.Salt == env2.Salt || env.Nonce == env2.Nonce {
		t.Fatal("salt/nonce must be random per snapshot")
	}
}

func TestPBKDF2KnownVector(t *testing.T) {
	// RFC 7914 section 11 PBKDF2-HMAC-SHA-256 test vector (c=1).
	got := pbkdf2SHA256([]byte("passwd"), []byte("salt"), 1, 64)
	want := "55ac046e56e3089fec1691c22544b605f94185216dde0465e68b9d57c20dacbc" +
		"49ca9cccf179b645991664b39d77ef317c71b845b1e30bd509112041d3a19783"
	if hex := toHex(got); hex != want {
		t.Fatalf("pbkdf2 mismatch:\n got %s\nwant %s", hex, want)
	}
}

func toHex(b []byte) string {
	const d = "0123456789abcdef"
	out := make([]byte, 0, len(b)*2)
	for _, x := range b {
		out = append(out, d[x>>4], d[x&15])
	}
	return string(out)
}

func TestServerClientFlow(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(store.Handler())
	defer srv.Close()
	ctx := context.Background()

	bad := NewClient(Config{Server: srv.URL, LicenseKey: "sc_nope"})
	if _, err := bad.License(ctx); err == nil {
		t.Fatal("invalid key must be rejected")
	}

	key, _, err := store.IssueLicense(24*time.Hour, "test")
	if err != nil {
		t.Fatal(err)
	}
	c := NewClient(Config{Server: srv.URL, LicenseKey: key})
	if st, err := c.License(ctx); err != nil || !st.Active {
		t.Fatalf("license: %+v %v", st, err)
	}
	if _, err := c.Pull(ctx); !IsNotFound(err) {
		t.Fatalf("empty store must 404, got %v", err)
	}

	env, _ := Encrypt([]byte("one"), "pw")
	rev, err := c.Push(ctx, env, 0)
	if err != nil || rev != 1 {
		t.Fatalf("first push: rev=%d err=%v", rev, err)
	}
	if _, err := c.Push(ctx, env, 0); !IsConflict(err) {
		t.Fatalf("stale push must conflict, got %v", err)
	}
	if rev, err := c.Push(ctx, env, 1); err != nil || rev != 2 {
		t.Fatalf("second push: rev=%d err=%v", rev, err)
	}
	st, err := c.Pull(ctx)
	if err != nil || st.Revision != 2 {
		t.Fatalf("pull: %+v %v", st, err)
	}
	plain, err := Decrypt(st.Envelope, "pw")
	if err != nil || string(plain) != "one" {
		t.Fatalf("decrypt pulled: %q %v", plain, err)
	}
}

func TestExpiredLicenseRejected(t *testing.T) {
	store, _ := NewStore(t.TempDir())
	srv := httptest.NewServer(store.Handler())
	defer srv.Close()
	key, _, _ := store.IssueLicense(-time.Hour, "expired")
	_, err := NewClient(Config{Server: srv.URL, LicenseKey: key}).License(context.Background())
	if err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("want expired error, got %v", err)
	}
}

func TestBuildSnapshotOnlyInstalledAgents(t *testing.T) {
	rep := doctor.Report{OS: "linux", Harnesses: []doctor.HarnessStatus{
		{ID: "claude", Installed: true, YoloActive: true},
		{ID: "codex", Installed: true},
		{ID: "agy", Installed: false},
	}}
	inst := syncer.InstalledReport{
		Addons: map[string][]string{"github-mcp": {"claude"}},
		Skills: map[string][]string{"b": {"claude"}, "a": {"claude"}},
	}
	s := Build(rep, inst, "box", time.Unix(0, 0))
	if len(s.Harnesses) != 2 || s.Harnesses[0].Mode != "yolo" || s.Harnesses[1].Mode != "safe" {
		t.Fatalf("harnesses: %+v", s.Harnesses)
	}
	if s.Skills[0] != "a" || s.Addons[0] != "github-mcp" {
		t.Fatalf("addons/skills: %+v", s)
	}
}

type fakeInstaller struct{ reqs []installer.Request }

func (f *fakeInstaller) Install(_ context.Context, r installer.Request, _ func(installer.Event)) ([]installer.ItemResult, error) {
	f.reqs = append(f.reqs, r)
	return nil, nil
}

type fakeSyncer struct{ reqs []syncer.Request }

func (f *fakeSyncer) Sync(r syncer.Request) ([]syncer.SyncItem, error) {
	f.reqs = append(f.reqs, r)
	return nil, nil
}

func TestRestoreGroupsByModeAndSyncsAddons(t *testing.T) {
	snap := Snapshot{
		SchemaVersion: SchemaVersion,
		Harnesses:     []HarnessEntry{{"claude", "yolo"}, {"codex", "safe"}, {"opencode", "yolo"}},
		Addons:        []string{"github-mcp"},
	}
	fi, fs := &fakeInstaller{}, &fakeSyncer{}
	if err := Restore(context.Background(), snap, fi, fs, false, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if len(fi.reqs) != 2 || fi.reqs[0].Mode != configpatch.ModeYolo || len(fi.reqs[0].HarnessIDs) != 2 {
		t.Fatalf("installer reqs: %+v", fi.reqs)
	}
	if len(fs.reqs) != 1 || len(fs.reqs[0].HarnessIDs) != 3 || fs.reqs[0].AddonIDs[0] != "github-mcp" {
		t.Fatalf("syncer reqs: %+v", fs.reqs)
	}
}

func TestParseSnapshotRejectsFutureSchema(t *testing.T) {
	if _, err := ParseSnapshot([]byte(`{"schemaVersion":99}`)); err == nil {
		t.Fatal("future schema must be rejected")
	}
}
