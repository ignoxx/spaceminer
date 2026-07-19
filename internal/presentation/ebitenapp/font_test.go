package ebitenapp

import (
	"os"
	"path/filepath"
	"testing"

	text "github.com/hajimehoshi/ebiten/v2/text/v2"
	"golang.org/x/image/font/gofont/goregular"
)

func TestUIFontLoadsLooseAssetAtRenderedSizesAndReusesFaces(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, filepath.FromSlash(UIFontAssetPath))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, goregular.TTF, 0o644); err != nil {
		t.Fatal(err)
	}
	runtime := newAssetRuntime(root)
	normal := runtime.fonts.face(1)
	if again := runtime.fonts.face(1); again != normal {
		t.Fatal("same rendered size did not reuse cached face")
	}
	large := runtime.fonts.face(2)
	if large == normal {
		t.Fatal("different rendered sizes reused one face")
	}
	if got := normal.(*text.GoTextFace).Size; got != 14 {
		t.Fatalf("normal face size = %v, want 14", got)
	}
	if got := large.(*text.GoTextFace).Size; got != 28 {
		t.Fatalf("large face size = %v, want 28", got)
	}
	if len(runtime.reported) != 0 {
		t.Fatalf("valid loose font reported errors: %v", runtime.reported)
	}
}

func TestUIFontMissingOrInvalidUsesReportedSizeAwareFallback(t *testing.T) {
	for name, prepare := range map[string]func(string) error{
		"missing": func(string) error { return nil },
		"invalid": func(root string) error {
			path := filepath.Join(root, filepath.FromSlash(UIFontAssetPath))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			return os.WriteFile(path, []byte("not a font"), 0o644)
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if err := prepare(root); err != nil {
				t.Fatal(err)
			}
			runtime := newAssetRuntime(root)
			face := runtime.fonts.face(1.5)
			if got := face.(*text.GoTextFace).Size; got != 21 {
				t.Fatalf("fallback face size = %v, want 21", got)
			}
			if again := runtime.fonts.face(1.5); again != face {
				t.Fatal("fallback face was not reused")
			}
			if runtime.reported[UIFontAssetPath] == "" {
				t.Fatal("missing/invalid loose font was not reported")
			}
		})
	}
}

func TestMissingUIFontMessageNamesActualRecovery(t *testing.T) {
	const want = `missing asset "fonts/Go-Regular.ttf"; using built-in Go Regular recovery face`
	if got := MissingAssetMessage(UIFontAssetPath); got != want {
		t.Fatalf("message = %q, want %q", got, want)
	}
	if got := MissingAssetMessage("images/ship.png"); got != `missing asset "images/ship.png"; using explicit placeholder` {
		t.Fatalf("image fallback message changed: %q", got)
	}
}
