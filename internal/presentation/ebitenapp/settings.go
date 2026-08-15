package ebitenapp

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/hajimehoshi/ebiten/v2"
)

const settingsVersion = 1

// Settings is local presentation configuration. It never affects simulation.
type Settings struct {
	Version              int               `json:"version"`
	WindowWidth          int               `json:"window_width"`
	WindowHeight         int               `json:"window_height"`
	WindowX              int               `json:"window_x"`
	WindowY              int               `json:"window_y"`
	WindowPositioned     bool              `json:"window_positioned"`
	VSync                bool              `json:"vsync"`
	MasterVolume         float64           `json:"master_volume"`
	Diagnostics          bool              `json:"diagnostics"`
	UIScale              float64           `json:"ui_scale"`
	TextScale            float64           `json:"text_scale"`
	ReducedEffects       bool              `json:"reduced_effects"`
	ColorblindIndicators bool              `json:"colorblind_indicators"`
	SpaceBackground      bool              `json:"space_background"`
	ShowOwnShipLabel     bool              `json:"show_own_ship_label"`
	BackgroundQuality    string            `json:"background_quality"`
	Panels               map[string]bool   `json:"panels"`
	Bindings             map[string]string `json:"bindings"`
}

func DefaultSettings() Settings {
	return Settings{
		Version: settingsVersion, WindowWidth: 1280, WindowHeight: 720, VSync: true,
		MasterVolume: 0.8, UIScale: 1, TextScale: 1,
		SpaceBackground: true, BackgroundQuality: backgroundQualityMedium,
		ShowOwnShipLabel: false,
		Panels:           map[string]bool{"chat": true},
		Bindings:         map[string]string{"controls": "F4", "station": "H", "world_map": "Tab", "diagnostics": "F3", "mine": "Space", "lock_heading": "Shift", "cancel_autopilot": "Escape", "settings": "F10"},
	}
}

func (s *Settings) normalize() {
	defaults := DefaultSettings()
	if s.WindowWidth < 640 {
		s.WindowWidth = defaults.WindowWidth
	}
	if s.WindowHeight < 360 {
		s.WindowHeight = defaults.WindowHeight
	}
	if s.UIScale < .75 || s.UIScale > 1.5 {
		s.UIScale = defaults.UIScale
	}
	if s.TextScale < .85 || s.TextScale > 1.4 {
		s.TextScale = defaults.TextScale
	}
	if s.MasterVolume < 0 {
		s.MasterVolume = 0
	}
	if s.MasterVolume > 1 {
		s.MasterVolume = 1
	}
	switch s.BackgroundQuality {
	case backgroundQualityLow, backgroundQualityMedium, backgroundQualityHigh:
	default:
		s.BackgroundQuality = defaults.BackgroundQuality
	}
	if s.Panels == nil {
		s.Panels = map[string]bool{}
	}
	for panel, expanded := range defaults.Panels {
		if _, ok := s.Panels[panel]; !ok {
			s.Panels[panel] = expanded
		}
	}
	delete(s.Panels, "status")
	delete(s.Panels, "minimap")
	if s.Bindings == nil {
		s.Bindings = map[string]string{}
	}
	for action, key := range defaults.Bindings {
		if s.Bindings[action] == "" {
			s.Bindings[action] = key
		}
	}
	used := map[string]string{}
	for _, action := range bindingActions() {
		key := s.Bindings[action]
		if _, ok := bindingKey(key); !ok || used[key] != "" {
			for _, candidate := range []string{defaults.Bindings[action], "H", "Tab", "F3", "F4", "F10", "Space", "Shift", "Escape", "M", "D", "C", "S"} {
				if _, valid := bindingKey(candidate); valid && used[candidate] == "" {
					key = candidate
					break
				}
			}
		}
		s.Bindings[action] = key
		used[key] = action
	}
	s.Version = settingsVersion
}

type settingsSliderSpec struct {
	min, max float64
}

func settingsSliderSpecFor(action string) (settingsSliderSpec, bool) {
	switch action {
	case "volume":
		return settingsSliderSpec{min: 0, max: 1}, true
	case "ui_scale":
		return settingsSliderSpec{min: .75, max: 1.5}, true
	case "text_scale":
		return settingsSliderSpec{min: .85, max: 1.4}, true
	default:
		return settingsSliderSpec{}, false
	}
}

func settingsSliderActions() []string {
	return []string{"volume", "ui_scale", "text_scale"}
}

func settingsSliderFraction(action string, value float64) float64 {
	spec, ok := settingsSliderSpecFor(action)
	if !ok || spec.max <= spec.min {
		return 0
	}
	return max(0, min(1, (value-spec.min)/(spec.max-spec.min)))
}

func settingsSliderValue(action string, fraction float64) (float64, bool) {
	spec, ok := settingsSliderSpecFor(action)
	if !ok {
		return 0, false
	}
	fraction = max(0, min(1, fraction))
	// Settings are intentionally quantized to hundredths. This keeps saved
	// values stable while still providing the fine-grained mouse control the
	// settings screen promises.
	return math.Round((spec.min+fraction*(spec.max-spec.min))*100) / 100, true
}

func LoadSettings(path string) (Settings, error) {
	settings := DefaultSettings()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return settings, nil
	}
	if err != nil {
		return settings, fmt.Errorf("read local settings: %w", err)
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return DefaultSettings(), fmt.Errorf("decode local settings: %w", err)
	}
	settings.normalize()
	return settings, nil
}

func SaveSettings(path string, settings Settings) error {
	settings.normalize()
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return fmt.Errorf("encode local settings: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create settings directory: %w", err)
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, data, 0o600); err != nil {
		return fmt.Errorf("write local settings: %w", err)
	}
	if err := os.Rename(temporary, path); err != nil {
		return fmt.Errorf("replace local settings: %w", err)
	}
	return nil
}

func DefaultSettingsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "spaceminer-settings.json"
	}
	return filepath.Join(dir, "spaceminer", "settings.json")
}

func bindingKey(name string) (ebiten.Key, bool) {
	keys := map[string]ebiten.Key{"H": ebiten.KeyH, "Tab": ebiten.KeyTab, "F3": ebiten.KeyF3, "F4": ebiten.KeyF4, "F10": ebiten.KeyF10, "Space": ebiten.KeySpace, "Shift": ebiten.KeyShift, "Escape": ebiten.KeyEscape, "M": ebiten.KeyM, "D": ebiten.KeyD, "C": ebiten.KeyC, "S": ebiten.KeyS}
	key, ok := keys[name]
	return key, ok
}

func bindingActions() []string {
	return []string{"controls", "station", "world_map", "diagnostics", "mine", "lock_heading", "cancel_autopilot", "settings"}
}

func assignBinding(settings *Settings, action, key string) error {
	if _, ok := bindingKey(key); !ok {
		return fmt.Errorf("%s is not a supported key", key)
	}
	for _, other := range bindingActions() {
		if other != action && settings.Bindings[other] == key {
			return fmt.Errorf("%s is already bound to %s", key, other)
		}
	}
	settings.Bindings[action] = key
	return nil
}
