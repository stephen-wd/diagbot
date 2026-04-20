package artifacts

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Store struct {
	root string
}

func New(root string) (*Store, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		root = ".data/artifacts"
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	return &Store{root: root}, nil
}

func (s *Store) Root() string {
	return s.root
}

func (s *Store) Save(issueRef, sourceRef string, lines []string, capturedAt time.Time) (string, int64, error) {
	if capturedAt.IsZero() {
		capturedAt = time.Now()
	}
	issueDir := sanitizePath(issueRef)
	name := capturedAt.UTC().Format("20060102T150405Z") + "-" + sanitizePath(sourceRef) + ".log"
	relPath := filepath.Join(issueDir, name)
	absPath := filepath.Join(s.root, relPath)
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		return "", 0, err
	}

	content := strings.Join(lines, "\n")
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	if err := os.WriteFile(absPath, []byte(content), 0o644); err != nil {
		return "", 0, err
	}

	info, err := os.Stat(absPath)
	if err != nil {
		return "", 0, err
	}
	return filepath.ToSlash(relPath), info.Size(), nil
}

func (s *Store) Resolve(relPath string) (string, error) {
	relPath = strings.TrimSpace(relPath)
	if relPath == "" {
		return "", fmt.Errorf("empty artifact path")
	}
	clean := filepath.Clean(relPath)
	if clean == "." || clean == "/" || strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		return "", fmt.Errorf("invalid artifact path")
	}
	absPath := filepath.Join(s.root, clean)
	rootWithSep := s.root + string(filepath.Separator)
	if absPath != s.root && !strings.HasPrefix(absPath, rootWithSep) {
		return "", fmt.Errorf("artifact path escapes root")
	}
	return absPath, nil
}

// PurgeOlderThan deletes artifacts whose mtime is older than maxAge and prunes
// any issue directories left empty. Returns the number of files removed. A
// non-positive maxAge is treated as "retention disabled" and the call is a
// no-op so operators can explicitly opt out.
func (s *Store) PurgeOlderThan(maxAge time.Duration) (int, error) {
	if maxAge <= 0 {
		return 0, nil
	}
	cutoff := time.Now().Add(-maxAge)

	entries, err := os.ReadDir(s.root)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}

	removed := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		issueDir := filepath.Join(s.root, entry.Name())
		count, err := purgeIssueDir(issueDir, cutoff)
		if err != nil {
			return removed, err
		}
		removed += count
	}
	return removed, nil
}

func purgeIssueDir(dir string, cutoff time.Time) (int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}

	removed := 0
	remaining := 0
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		info, err := entry.Info()
		if err != nil {
			remaining++
			continue
		}
		if entry.IsDir() {
			remaining++
			continue
		}
		if info.ModTime().Before(cutoff) {
			if err := os.Remove(path); err != nil {
				return removed, err
			}
			removed++
			continue
		}
		remaining++
	}

	if remaining == 0 {
		if err := os.Remove(dir); err != nil && !os.IsNotExist(err) {
			return removed, err
		}
	}
	return removed, nil
}

func sanitizePath(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" {
		return "unknown"
	}
	replacer := strings.NewReplacer(
		"/", "_",
		"\\", "_",
		"#", "_",
		":", "_",
		" ", "_",
	)
	value = replacer.Replace(value)
	var b strings.Builder
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r)
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '_' || r == '-' || r == '.':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	result := strings.Trim(b.String(), "._-")
	if result == "" {
		return "unknown"
	}
	return result
}
