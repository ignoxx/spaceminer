package foundation

import (
	"path/filepath"
	"testing"
)

func TestDefaultWindowsUseReferenceAspectRatio(t *testing.T) {
	windows := []struct {
		window Window
		title  string
	}{{ClientWindow(), "debug"}, {ShowcaseWindow(), "Spaceminer · Presentation Lab"}}
	for _, fixture := range windows {
		window := fixture.window
		if err := window.Validate(); err != nil {
			t.Fatalf("default window is invalid: %v", err)
		}
		if window.Title != fixture.title {
			t.Fatalf("window title = %q, want %q", window.Title, fixture.title)
		}
		if window.Width*ReferenceHeight != window.Height*ReferenceWidth {
			t.Fatalf("window %q does not preserve reference aspect ratio", window.Title)
		}
	}
}

func TestAssetRootIsBesideExecutable(t *testing.T) {
	executable := filepath.Join("release", "spaceminer-client")
	want := filepath.Join("release", "assets")
	if got := AssetRoot(executable); got != want {
		t.Fatalf("AssetRoot() = %q, want %q", got, want)
	}
}

func TestDebugClientWindowTitleAlwaysContainsDebug(t *testing.T) {
	tests := map[string]string{
		"":                          "debug",
		"Spaceminer Dev Client One": "Spaceminer Dev Client One debug",
		"custom debug client":       "custom debug client",
		"DEBUG":                     "DEBUG debug",
	}
	for input, want := range tests {
		if got := DebugClientWindowTitle(input); got != want {
			t.Errorf("DebugClientWindowTitle(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestEndpointValidation(t *testing.T) {
	tests := []struct {
		name    string
		address string
		wantErr bool
	}{
		{name: "local websocket", address: DefaultServerAddress},
		{name: "secure websocket", address: "wss://play.example.test/game"},
		{name: "missing host", address: "ws:///game", wantErr: true},
		{name: "wrong scheme", address: "https://example.test", wantErr: true},
		{name: "not a URL", address: "://", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := (Endpoint{ServerAddress: tt.address}).Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
