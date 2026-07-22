// Package foundation contains configuration shared by bootable entry points.
package foundation

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const (
	// ReferenceWidth and ReferenceHeight define the immediate-mode UI canvas.
	ReferenceWidth  = 2560
	ReferenceHeight = 1440

	DefaultWindowWidth   = 1280
	DefaultWindowHeight  = 720
	DefaultServerAddress = "ws://127.0.0.1:8080"
)

// Window describes a desktop window while preserving a fixed reference canvas.
type Window struct {
	Title      string
	Width      int
	Height     int
	X          int
	Y          int
	Positioned bool
}

// ExecutableAssetRoot resolves the loose asset bundle beside the executable.
func ExecutableAssetRoot() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolve executable path: %w", err)
	}
	return AssetRoot(executable), nil
}

// AssetRoot derives the loose bundle location from an executable path.
func AssetRoot(executable string) string {
	return filepath.Join(filepath.Dir(executable), "assets")
}

func ClientWindow() Window {
	return Window{Title: "debug", Width: DefaultWindowWidth, Height: DefaultWindowHeight}
}

// DebugClientWindowTitle preserves a useful caller-supplied label while making
// every game-client window identifiable to local window-manager rules.
func DebugClientWindowTitle(title string) string {
	if strings.Contains(title, "debug") {
		return title
	}
	if title == "" {
		return "debug"
	}
	return title + " debug"
}

func ShowcaseWindow() Window {
	return Window{Title: "Spaceminer · Presentation Lab", Width: DefaultWindowWidth, Height: DefaultWindowHeight}
}

func (w Window) Validate() error {
	if w.Title == "" {
		return fmt.Errorf("window title must not be empty")
	}
	if w.Width <= 0 || w.Height <= 0 {
		return fmt.Errorf("window dimensions must be positive")
	}
	if w.Positioned && (w.X < 0 || w.Y < 0) {
		return fmt.Errorf("window position must not be negative")
	}
	return nil
}

// Endpoint is the selected address for a networked client or bot.
type Endpoint struct {
	ServerAddress string
}

func (e Endpoint) Validate() error {
	u, err := url.ParseRequestURI(e.ServerAddress)
	if err != nil {
		return fmt.Errorf("invalid server address: %w", err)
	}
	if u.Scheme != "ws" && u.Scheme != "wss" {
		return fmt.Errorf("server address must use ws or wss")
	}
	if u.Host == "" {
		return fmt.Errorf("server address must include a host")
	}
	return nil
}
