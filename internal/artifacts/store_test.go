package artifacts

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPurgeOlderThanRemovesExpiredFiles(t *testing.T) {
	root := t.TempDir()
	store, err := New(root)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}

	old := time.Now().Add(-10 * 24 * time.Hour)
	recent := time.Now()

	oldPath, _, err := store.Save("acme/order-service#1", "ssh-old", []string{"old log"}, old)
	if err != nil {
		t.Fatalf("save old: %v", err)
	}
	recentPath, _, err := store.Save("acme/order-service#2", "ssh-recent", []string{"new log"}, recent)
	if err != nil {
		t.Fatalf("save recent: %v", err)
	}

	backdate(t, filepath.Join(root, oldPath), old)

	removed, err := store.PurgeOlderThan(7 * 24 * time.Hour)
	if err != nil {
		t.Fatalf("purge: %v", err)
	}
	if removed != 1 {
		t.Fatalf("expected 1 removed, got %d", removed)
	}

	if _, err := os.Stat(filepath.Join(root, oldPath)); !os.IsNotExist(err) {
		t.Fatalf("expected old artifact removed, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(root, recentPath)); err != nil {
		t.Fatalf("expected recent artifact kept, stat err=%v", err)
	}
}

func TestPurgeOlderThanRemovesEmptyIssueDirectories(t *testing.T) {
	root := t.TempDir()
	store, err := New(root)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}

	old := time.Now().Add(-10 * 24 * time.Hour)
	rel, _, err := store.Save("acme/order-service#42", "ssh-old", []string{"gone"}, old)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	backdate(t, filepath.Join(root, rel), old)

	if _, err := store.PurgeOlderThan(24 * time.Hour); err != nil {
		t.Fatalf("purge: %v", err)
	}

	issueDir := filepath.Dir(filepath.Join(root, rel))
	if _, err := os.Stat(issueDir); !os.IsNotExist(err) {
		t.Fatalf("expected empty issue dir removed, stat err=%v", err)
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatalf("root should remain: %v", err)
	}
}

func TestPurgeOlderThanNoopForZeroOrNegativeMaxAge(t *testing.T) {
	root := t.TempDir()
	store, err := New(root)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}

	old := time.Now().Add(-100 * 24 * time.Hour)
	rel, _, err := store.Save("acme/order-service#99", "ssh-old", []string{"keep"}, old)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	backdate(t, filepath.Join(root, rel), old)

	removed, err := store.PurgeOlderThan(0)
	if err != nil {
		t.Fatalf("purge: %v", err)
	}
	if removed != 0 {
		t.Fatalf("expected 0 removed for zero maxAge, got %d", removed)
	}
	if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
		t.Fatalf("artifact should have been kept: %v", err)
	}
}

func backdate(t *testing.T, path string, when time.Time) {
	t.Helper()
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatalf("chtimes %s: %v", path, err)
	}
}
