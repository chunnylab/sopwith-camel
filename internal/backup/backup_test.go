package backup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveAndRestoreExistingFile(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(filepath.Join(dir, "backups"))
	target := filepath.Join(dir, "settings.json")

	original := []byte("{\"theme\":\"dark\"}\n")
	if err := os.WriteFile(target, original, 0o600); err != nil {
		t.Fatal(err)
	}

	snap, err := store.Save(target)
	if err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if !snap.Existed {
		t.Fatal("snap.Existed = false, want true")
	}

	if err := os.WriteFile(target, []byte("{\"theme\":\"light\"}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := store.Restore(snap.ID); err != nil {
		t.Fatalf("Restore() error = %v", err)
	}

	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(original) {
		t.Fatalf("restored content = %q, want %q", got, original)
	}
}

func TestSaveAndRestoreMissingFileRemovesCreatedFile(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(filepath.Join(dir, "backups"))
	target := filepath.Join(dir, "new-config.json")

	snap, err := store.Save(target)
	if err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if snap.Existed {
		t.Fatal("snap.Existed = true, want false")
	}

	if err := WriteFileAtomic(target, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := store.Restore(snap.ID); err != nil {
		t.Fatalf("Restore() error = %v", err)
	}

	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be removed on restore, err = %v", target, err)
	}
}

func TestRestoreRejectsPathTraversal(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "backups"))
	for _, bad := range []string{"../etc/passwd", "a/b", "", "..", "foo\\bar"} {
		if err := store.Restore(bad); err == nil {
			t.Errorf("Restore(%q) expected error, got nil", bad)
		}
	}
}
