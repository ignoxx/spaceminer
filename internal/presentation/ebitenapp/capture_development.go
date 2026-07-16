//go:build !production

package ebitenapp

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	gameclient "github.com/ignoxx/spaceminer/internal/client"
	"github.com/ignoxx/spaceminer/internal/movement"
)

type developmentCapture struct {
	directory     string
	interval      time.Duration
	started       time.Time
	lastImage     time.Time
	lastState     capturedState
	haveState     bool
	pendingReason string
	sequence      int
	timeline      *os.File
	encoder       *json.Encoder
	err           error
	writePNG      func(string, *ebiten.Image) error
}

type captureEvent struct {
	Type      string         `json:"type"`
	ElapsedMS int64          `json:"elapsed_ms"`
	Name      string         `json:"name,omitempty"`
	Reason    string         `json:"reason,omitempty"`
	Image     string         `json:"image,omitempty"`
	Details   map[string]any `json:"details,omitempty"`
	State     *capturedState `json:"state,omitempty"`
}

type capturedState struct {
	Viewport       capturedViewport `json:"viewport"`
	Player         capturedPoint    `json:"player"`
	Ships          int              `json:"ships"`
	Asteroids      int              `json:"asteroids"`
	Mining         bool             `json:"mining"`
	Docked         bool             `json:"docked"`
	StationOpen    bool             `json:"station_open"`
	StationTab     int              `json:"station_tab"`
	WorldMapOpen   bool             `json:"world_map_open"`
	SettingsOpen   bool             `json:"settings_open"`
	ProfileOpen    bool             `json:"profile_open"`
	ExpeditionOpen bool             `json:"expedition_open"`
}

type capturedViewport struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

type capturedPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type disabledCapture struct{}

func newCaptureSink(config CaptureConfig) (captureSink, error) {
	if config.Directory == "" {
		return disabledCapture{}, nil
	}
	if config.Interval <= 0 {
		return nil, fmt.Errorf("capture interval must be positive")
	}
	directory := filepath.Clean(config.Directory)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return nil, fmt.Errorf("create capture directory: %w", err)
	}
	timeline, err := os.Create(filepath.Join(directory, "timeline.jsonl"))
	if err != nil {
		return nil, fmt.Errorf("create capture timeline: %w", err)
	}
	return &developmentCapture{
		directory: directory, interval: config.Interval, started: time.Now(),
		pendingReason: "initial", timeline: timeline, encoder: json.NewEncoder(timeline), writePNG: writeCapturePNG,
	}, nil
}

func (disabledCapture) Action(string, map[string]any, time.Time)             {}
func (disabledCapture) Correction(movement.Point, movement.Point, time.Time) {}
func (disabledCapture) Draw(*ebiten.Image, *game, time.Time)                 {}
func (disabledCapture) Err() error                                           { return nil }
func (disabledCapture) Close() error                                         { return nil }

func (c *developmentCapture) Action(name string, details map[string]any, now time.Time) {
	if c.err != nil {
		return
	}
	c.write(captureEvent{Type: "action", ElapsedMS: c.elapsed(now), Name: name, Details: details})
}

func (c *developmentCapture) Correction(local, authoritative movement.Point, now time.Time) {
	if c.err != nil {
		return
	}
	distance := math.Hypot(local.X-authoritative.X, local.Y-authoritative.Y)
	if distance < gameclient.SevereCorrectionDistance {
		return
	}
	c.write(captureEvent{Type: "anomaly", ElapsedMS: c.elapsed(now), Name: "severe_movement_correction", Details: map[string]any{
		"distance":      distance,
		"local":         capturedPoint{X: local.X, Y: local.Y},
		"authoritative": capturedPoint{X: authoritative.X, Y: authoritative.Y},
	}})
	c.pendingReason = "movement_correction"
}

func (c *developmentCapture) Draw(screen *ebiten.Image, g *game, now time.Time) {
	if c.err != nil {
		return
	}
	state := captureState(g, now)
	reason := c.pendingReason
	if reason == "" && c.haveState && state.uiStateChanged(c.lastState) {
		reason = "state_change"
	}
	if reason == "" && (c.lastImage.IsZero() || now.Sub(c.lastImage) >= c.interval) {
		reason = "periodic"
	}
	c.lastState, c.haveState = state, true
	if reason == "" {
		return
	}
	c.sequence++
	name := fmt.Sprintf("%04d-%s.png", c.sequence, reason)
	if err := c.writePNG(filepath.Join(c.directory, name), screen); err != nil {
		c.err = fmt.Errorf("write capture image: %w", err)
		return
	}
	c.write(captureEvent{Type: "checkpoint", ElapsedMS: c.elapsed(now), Reason: reason, Image: name, State: &state})
	c.pendingReason = ""
	c.lastImage = now
}

func (c *developmentCapture) Err() error { return c.err }

func (c *developmentCapture) Close() error {
	if c.timeline == nil {
		return c.err
	}
	closeErr := c.timeline.Close()
	c.timeline = nil
	if c.err != nil {
		return c.err
	}
	if closeErr != nil {
		return fmt.Errorf("close capture timeline: %w", closeErr)
	}
	return nil
}

func (c *developmentCapture) elapsed(now time.Time) int64 {
	return now.Sub(c.started).Milliseconds()
}

func (c *developmentCapture) write(event captureEvent) {
	if c.err == nil {
		if err := c.encoder.Encode(event); err != nil {
			c.err = fmt.Errorf("write capture timeline: %w", err)
		}
	}
}

func captureState(g *game, now time.Time) capturedState {
	state := capturedState{
		Viewport: capturedViewport{Width: g.width, Height: g.height},
		Ships:    len(g.flights), Asteroids: len(g.asteroids),
		StationOpen: g.stationOpen, StationTab: g.stationTab, WorldMapOpen: g.worldMapOpen,
		SettingsOpen: g.settingsOpen, ProfileOpen: g.profileOpen,
		ExpeditionOpen: g.expeditionSummary != nil,
	}
	if g.mining != nil {
		state.Mining = g.mining.MiningIntent
	}
	if g.station != nil {
		state.Docked = g.station.Docked
	}
	if g.session != nil {
		if flight := g.flights[g.session.Initial.World.PlayerShipID]; flight != nil {
			point := flight.State.At(now).Position
			state.Player = capturedPoint{X: point.X, Y: point.Y}
		}
	}
	return state
}

func (s capturedState) uiStateChanged(previous capturedState) bool {
	return s.Viewport != previous.Viewport || s.Mining != previous.Mining || s.Docked != previous.Docked ||
		s.StationOpen != previous.StationOpen || s.StationTab != previous.StationTab || s.WorldMapOpen != previous.WorldMapOpen ||
		s.SettingsOpen != previous.SettingsOpen || s.ProfileOpen != previous.ProfileOpen ||
		s.ExpeditionOpen != previous.ExpeditionOpen
}

func writeCapturePNG(path string, screen *ebiten.Image) error {
	bounds := screen.Bounds()
	pixels := make([]byte, 4*bounds.Dx()*bounds.Dy())
	screen.ReadPixels(pixels)
	return writePixelsPNG(path, bounds.Dx(), bounds.Dy(), pixels)
}

func writePixelsPNG(path string, width, height int, pixels []byte) error {
	rgba := image.NewRGBA(image.Rect(0, 0, width, height))
	copy(rgba.Pix, pixels)
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(file, rgba); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}
