//go:build !production

package ebitenapp

import (
	"bufio"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	gameclient "github.com/ignoxx/spaceminer/internal/client"
)

func TestDevelopmentCaptureWritesSparseTimelineAndPNGs(t *testing.T) {
	directory := t.TempDir()
	sink, err := newCaptureSink(CaptureConfig{Directory: directory, Interval: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	capture := sink.(*developmentCapture)
	capture.writePNG = func(path string, _ *ebiten.Image) error {
		return os.WriteFile(path, []byte("test PNG placeholder"), 0o644)
	}
	g := &game{width: 4, height: 3, flights: map[string]*gameclient.Flight{}, asteroids: map[string]asteroidView{}}
	now := capture.started.Add(time.Millisecond)

	capture.Draw(nil, g, now)
	capture.Draw(nil, g, now.Add(time.Millisecond))
	capture.Action("move_to", map[string]any{"x": 2.0, "y": 3.0}, now.Add(2*time.Millisecond))
	g.settingsOpen = true
	capture.Draw(nil, g, now.Add(3*time.Millisecond))
	if err := capture.Close(); err != nil {
		t.Fatal(err)
	}

	images, err := filepath.Glob(filepath.Join(directory, "*.png"))
	if err != nil {
		t.Fatal(err)
	}
	if len(images) != 2 {
		t.Fatalf("PNG count = %d, want 2", len(images))
	}

	file, err := os.Open(filepath.Join(directory, "timeline.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var events []captureEvent
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		var event captureEvent
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			t.Fatal(err)
		}
		events = append(events, event)
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 {
		t.Fatalf("event count = %d, want 3", len(events))
	}
	if events[0].Type != "checkpoint" || events[0].Reason != "initial" {
		t.Fatalf("first event = %#v, want initial checkpoint", events[0])
	}
	if events[1].Type != "action" || events[1].Name != "move_to" {
		t.Fatalf("second event = %#v, want move action", events[1])
	}
	if events[2].Type != "checkpoint" || events[2].Reason != "state_change" || !events[2].State.SettingsOpen {
		t.Fatalf("third event = %#v, want settings state checkpoint", events[2])
	}
}

func TestWritePixelsPNG(t *testing.T) {
	path := filepath.Join(t.TempDir(), "frame.png")
	pixels := []byte{
		12, 34, 56, 255, 78, 90, 123, 255,
		45, 67, 89, 255, 210, 220, 230, 255,
	}
	if err := writePixelsPNG(path, 2, 2, pixels); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	image, err := png.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	if image.Bounds().Dx() != 2 || image.Bounds().Dy() != 2 {
		t.Fatalf("PNG bounds = %v, want 2x2", image.Bounds())
	}
}

func TestDevelopmentCaptureRejectsNonPositiveInterval(t *testing.T) {
	if _, err := newCaptureSink(CaptureConfig{Directory: t.TempDir()}); err == nil {
		t.Fatal("expected an invalid interval error")
	}
}
