package assets

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCachedFileRetainsPreviousValidResourceAfterInvalidEdit(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "shaders", "world.kage")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("valid"), 0o644); err != nil {
		t.Fatal(err)
	}
	cache := NewCachedFile[string](root, "shaders/world.kage")
	decode := func(data []byte) (string, error) {
		if string(data) == "invalid" {
			return "", errors.New("invalid source")
		}
		return string(data), nil
	}
	if value, changed, err := cache.Load(decode); err != nil || !changed || value != "valid" {
		t.Fatalf("initial load = %q, %v, %v", value, changed, err)
	}
	if value, changed, err := cache.Load(decode); err != nil || changed || value != "valid" {
		t.Fatalf("unchanged load = %q, %v, %v", value, changed, err)
	}
	if err := os.WriteFile(path, []byte("invalid"), 0o644); err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().Add(time.Second)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if value, changed, err := cache.Load(decode); err == nil || changed || value != "valid" {
		t.Fatalf("invalid reload = %q, %v, %v", value, changed, err)
	}
}

func TestCachedFileDoesNotRecreateResourceWhenOnlyTimestampChanges(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "image.png")
	if err := os.WriteFile(path, []byte("same"), 0o644); err != nil {
		t.Fatal(err)
	}
	cache := NewCachedFile[string](root, "image.png")
	loads := 0
	decode := func(data []byte) (string, error) { loads++; return string(data), nil }
	if _, changed, err := cache.Load(decode); err != nil || !changed {
		t.Fatalf("initial load changed=%v err=%v", changed, err)
	}
	stamp := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if _, changed, err := cache.Load(decode); err != nil || changed || loads != 1 {
		t.Fatalf("timestamp-only reload changed=%v loads=%d err=%v", changed, loads, err)
	}
}
