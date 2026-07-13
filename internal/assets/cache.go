package assets

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Fingerprint identifies a loose asset revision without tying callers to a
// renderer. ModTime and Size are sufficient for the development watcher; a
// release build can keep the cache for the lifetime of the process.
type Fingerprint struct {
	ModTime time.Time
	Size    int64
	Digest  [sha256.Size]byte
}

// CachedFile keeps the last valid decoded value for one logical loose asset.
// An invalid edit is reported but never replaces that value.
type CachedFile[T any] struct {
	root        string
	logicalPath string
	fingerprint Fingerprint
	observed    Fingerprint
	value       T
	valid       bool
	lastErr     error
}

func NewCachedFile[T any](root, logicalPath string) *CachedFile[T] {
	return &CachedFile[T]{root: root, logicalPath: logicalPath}
}

func (f *CachedFile[T]) LogicalPath() string { return f.logicalPath }

// Load decodes only when the loose file's contents change. It returns changed
// only when a new valid value replaces the cached one.
func (f *CachedFile[T]) Load(decode func([]byte) (T, error)) (value T, changed bool, err error) {
	path := filepath.Join(f.root, filepath.FromSlash(f.logicalPath))
	info, statErr := os.Stat(path)
	if statErr != nil || info.IsDir() {
		if f.valid {
			return f.value, false, fmt.Errorf("missing asset %q; retaining previous valid resource", f.logicalPath)
		}
		return value, false, fmt.Errorf("missing asset %q", f.logicalPath)
	}
	next := Fingerprint{ModTime: info.ModTime(), Size: info.Size()}
	if next.ModTime == f.observed.ModTime && next.Size == f.observed.Size {
		return f.value, false, f.lastErr
	}
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		if f.valid {
			return f.value, false, fmt.Errorf("read asset %q: %w; retaining previous valid resource", f.logicalPath, readErr)
		}
		return value, false, fmt.Errorf("read asset %q: %w", f.logicalPath, readErr)
	}
	next.Digest = sha256.Sum256(data)
	f.observed = next
	if f.valid && next.Digest == f.fingerprint.Digest {
		f.fingerprint = next
		f.lastErr = nil
		return f.value, false, nil
	}
	decoded, decodeErr := decode(data)
	if decodeErr != nil {
		f.lastErr = fmt.Errorf("decode asset %q: %w", f.logicalPath, decodeErr)
		if f.valid {
			f.lastErr = fmt.Errorf("decode asset %q: %w; retaining previous valid resource", f.logicalPath, decodeErr)
			return f.value, false, f.lastErr
		}
		return value, false, f.lastErr
	}
	f.value, f.valid, f.fingerprint, f.lastErr = decoded, true, next, nil
	return f.value, true, nil
}
