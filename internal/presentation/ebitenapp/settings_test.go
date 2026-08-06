package ebitenapp

import (
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/session"
)

func TestSettingsRoundTripAndNormalize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "settings.json")
	want := DefaultSettings()
	want.UIScale = 1.25
	want.TextScale = 1.1
	want.Bindings["mine"] = "M"
	if err := SaveSettings(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := LoadSettings(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.UIScale != 1.25 || got.TextScale != 1.1 || got.Bindings["mine"] != "M" {
		t.Fatalf("loaded settings = %+v", got)
	}
}

func TestSettingsSlidersExposeFineMouseRanges(t *testing.T) {
	for _, test := range []struct {
		action   string
		minimum  float64
		maximum  float64
		midpoint float64
	}{
		{action: "volume", minimum: 0, maximum: 1, midpoint: .5},
		{action: "ui_scale", minimum: .75, maximum: 1.5, midpoint: 1.13},
		{action: "text_scale", minimum: .85, maximum: 1.4, midpoint: 1.13},
	} {
		t.Run(test.action, func(t *testing.T) {
			minimum, ok := settingsSliderValue(test.action, 0)
			if !ok || minimum != test.minimum {
				t.Fatalf("minimum = %.2f/%t, want %.2f", minimum, ok, test.minimum)
			}
			maximum, ok := settingsSliderValue(test.action, 1)
			if !ok || maximum != test.maximum {
				t.Fatalf("maximum = %.2f/%t, want %.2f", maximum, ok, test.maximum)
			}
			midpoint, ok := settingsSliderValue(test.action, .5)
			if !ok || midpoint != test.midpoint {
				t.Fatalf("midpoint = %.2f/%t, want %.2f", midpoint, ok, test.midpoint)
			}
		})
	}
}

func TestSettingsSliderUpdatesWhileMouseIsHeld(t *testing.T) {
	g := &game{settings: DefaultSettings(), settingsOpen: true, width: 1280, height: 720}
	layout := settingsPanelLayout(layoutFor(g.width, g.height, g.settings.UIScale).Map)
	track := settingsSliderTrack(layout.Rows["ui_scale"])
	if err := g.updatePointer(time.Unix(1, 0), int(track.x), int(track.y), true, true); err != nil {
		t.Fatal(err)
	}
	if g.settingsSlider != "ui_scale" || g.settings.UIScale != .75 {
		t.Fatalf("slider start = %q, HUD scale %.2f; want ui_scale/.75", g.settingsSlider, g.settings.UIScale)
	}
	if err := g.updatePointer(time.Unix(1, 0), int(track.x+track.width/2), int(track.y), false, true); err != nil {
		t.Fatal(err)
	}
	if g.settings.UIScale < 1.1 || g.settings.UIScale > 1.15 {
		t.Fatalf("held slider HUD scale = %.2f, want ~1.13", g.settings.UIScale)
	}
	if err := g.updatePointer(time.Unix(1, 0), int(track.x+track.width/2), int(track.y), false, false); err != nil {
		t.Fatal(err)
	}
	if g.settingsSlider != "" {
		t.Fatalf("slider remained active after release: %q", g.settingsSlider)
	}
}

func TestBackgroundSettingsDefaultAndNormalize(t *testing.T) {
	settings := DefaultSettings()
	if !settings.SpaceBackground || settings.BackgroundQuality != backgroundQualityMedium {
		t.Fatalf("background defaults = enabled %t quality %q", settings.SpaceBackground, settings.BackgroundQuality)
	}
	settings.BackgroundQuality = "ultra"
	settings.normalize()
	if settings.BackgroundQuality != backgroundQualityMedium {
		t.Fatalf("invalid quality normalized to %q", settings.BackgroundQuality)
	}
}

func TestBindingRejectsConflictAndPersistsUniqueAssignment(t *testing.T) {
	s := DefaultSettings()
	if s.Bindings["station"] != "H" {
		t.Fatalf("station binding = %q, want H", s.Bindings["station"])
	}
	if s.Bindings["controls"] != "F4" {
		t.Fatalf("controls binding = %q, want F4", s.Bindings["controls"])
	}
	if s.Bindings["lock_heading"] != "Shift" {
		t.Fatalf("heading lock binding = %q, want Shift", s.Bindings["lock_heading"])
	}
	if err := assignBinding(&s, "mine", "Tab"); err == nil {
		t.Fatal("accepted duplicate binding")
	}
	if err := assignBinding(&s, "mine", "M"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := SaveSettings(path, s); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadSettings(path)
	if err != nil || loaded.Bindings["mine"] != "M" {
		t.Fatalf("loaded=%+v err=%v", loaded.Bindings, err)
	}
}

func TestSettingsNormalizationRepairsPersistedCollisionsDeterministically(t *testing.T) {
	s := DefaultSettings()
	s.Bindings["world_map"] = "Space"
	s.Bindings["mine"] = "Space"
	s.normalize()
	seen := map[string]bool{}
	for _, action := range bindingActions() {
		key := s.Bindings[action]
		if seen[key] {
			t.Fatalf("collision remained in %+v", s.Bindings)
		}
		seen[key] = true
	}
}

func TestResponsiveLayoutKeepsPanelsEdgeAnchored(t *testing.T) {
	standard := layoutFor(2560, 1440, 1)
	wide := layoutFor(3440, 1440, 1)
	if standard.Chat.x != wide.Chat.x {
		t.Fatal("chat moved away from its edge anchor on ultrawide layout")
	}
	if got := wide.FlightConsole.Bounds.x + wide.FlightConsole.Bounds.width/2; math.Abs(float64(got-1720)) > .001 {
		t.Fatalf("bottom console center = %.1f, want 1720", got)
	}
	if got := wide.SettingsButton.x + wide.SettingsButton.width; got > 3440 || got < 3440-92 {
		t.Fatalf("rail right anchor = %.1f, want near 3440", got)
	}
	if got := wide.Notifications.x + wide.Notifications.width/2; math.Abs(float64(got-float32(3440)/2)) > 2 {
		t.Fatalf("notifications not top-centered on ultrawide: center=%.1f", got)
	}
}

func TestFlightConsoleIsBottomCenteredAndExpeditionChromeIsEdgeAnchored(t *testing.T) {
	for _, size := range [][2]int{{1280, 720}, {1506, 947}, {2560, 1440}, {3440, 1440}} {
		layout := layoutFor(size[0], size[1], 1)
		if got := layout.FlightConsole.Bounds.x + layout.FlightConsole.Bounds.width/2; math.Abs(float64(got-float32(size[0])/2)) > .001 {
			t.Fatalf("%dx%d console center %.1f, want %.1f", size[0], size[1], got, float32(size[0])/2)
		}
		if got := layout.FlightConsole.Minimap.x + layout.FlightConsole.Minimap.width/2; math.Abs(float64(got-float32(size[0])/2)) > .001 {
			t.Fatalf("%dx%d radar center %.1f, want %.1f", size[0], size[1], got, float32(size[0])/2)
		}
		if !layout.FlightConsole.Bounds.contains(layout.FlightConsole.Minimap.x, layout.FlightConsole.Minimap.y) ||
			!layout.FlightConsole.Bounds.contains(layout.FlightConsole.Minimap.x+layout.FlightConsole.Minimap.width, layout.FlightConsole.Minimap.y+layout.FlightConsole.Minimap.height) {
			t.Fatalf("%dx%d radar escaped composed console: console=%+v radar=%+v", size[0], size[1], layout.FlightConsole.Bounds, layout.FlightConsole.Minimap)
		}
		if layout.MapButton.width <= 0 || layout.MapButton.height <= 0 || layout.SettingsButton.width <= 0 {
			t.Fatalf("%dx%d rail buttons missing: map=%+v settings=%+v", size[0], size[1], layout.MapButton, layout.SettingsButton)
		}
		if layout.Chat.y >= layout.FlightConsole.Bounds.y {
			t.Fatalf("%dx%d chat sits on top of console", size[0], size[1])
		}
	}
}

func TestPanelModesNormalizeAndToggleWithoutLosingPersistedChoice(t *testing.T) {
	settings := DefaultSettings()
	setPanelExpanded(&settings, "chat", false)
	if panelExpanded(settings, "chat") {
		t.Fatal("chat did not retain collapsed mode")
	}
	if !togglePanelExpanded(&settings, "chat") || !panelExpanded(settings, "chat") {
		t.Fatal("chat did not return to expanded mode")
	}
	settings.normalize()
	if _, configurable := settings.Panels["minimap"]; configurable {
		t.Fatal("always-visible flight scope remained a configurable panel")
	}
}

func TestSettingsLayoutExposesGameCategoriesAndHeadingBinding(t *testing.T) {
	layout := settingsPanelLayout(layoutFor(1280, 720, 1).Map)
	for _, action := range []string{"vsync", "volume", "ui_scale", "chat", "lock_heading", "mine", "world_map"} {
		row, ok := layout.Rows[action]
		if !ok || !layout.Panel.contains(row.x, row.y) || !layout.Panel.contains(row.x+row.width, row.y+row.height) {
			t.Fatalf("%s row missing or outside settings panel: %+v", action, row)
		}
	}
}

func TestSettingsRowsStayInsideTheirColumns(t *testing.T) {
	for _, size := range [][2]int{{1280, 720}, {1600, 900}, {2560, 1440}} {
		for _, userScale := range []float64{.75, 1, 1.5} {
			layout := settingsPanelLayout(layoutFor(size[0], size[1], userScale).Map)
			columns := map[string]rectangle{
				"display":   layout.Display,
				"interface": layout.Interface,
				"controls":  layout.Controls,
			}
			groups := map[string][]string{
				"display":   {"vsync", "volume", "background", "quality", "reduced"},
				"interface": {"ui_scale", "text_scale", "indicators", "chat"},
				"controls":  {"lock_heading", "mine", "world_map", "cancel_autopilot", "station", "diagnostics", "settings", "controls"},
			}
			for columnName, names := range groups {
				column := columns[columnName]
				for _, name := range names {
					row := layout.Rows[name]
					if row.x < column.x || row.y < column.y || row.x+row.width > column.x+column.width || row.y+row.height > column.y+column.height {
						t.Fatalf("%dx%d scale %.2f %s row escaped %s column: row=%+v column=%+v", size[0], size[1], userScale, name, columnName, row, column)
					}
				}
			}
		}
	}
}

func TestResponsiveLayoutBoundsPanelsAndPreservesWorldCenter(t *testing.T) {
	sizes := [][2]int{{1280, 720}, {1284, 759}, {1600, 900}, {1920, 1080}, {2560, 1440}, {3440, 1440}}
	overlaps := func(a, b rectangle) bool {
		return a.x < b.x+b.width && a.x+a.width > b.x && a.y < b.y+b.height && a.y+a.height > b.y
	}
	for _, size := range sizes {
		for _, scale := range []float64{.75, 1, 1.5} {
			layout := layoutFor(size[0], size[1], scale)
			panels := map[string]rectangle{
				"console": layout.FlightConsole.Bounds, "chat": layout.Chat, "minimap": layout.FlightConsole.Minimap,
				"map": layout.Map, "diagnostics": layout.Diagnostics, "station": layout.Station,
				"profile": layout.Profile, "controls": layout.Controls, "notifications": layout.Notifications,
			}
			for name, panel := range panels {
				if panel.x < 0 || panel.y < 0 || panel.width <= 0 || panel.height <= 0 ||
					panel.x+panel.width > float32(size[0]) || panel.y+panel.height > float32(size[1]) {
					t.Fatalf("%dx%d scale %.2f %s outside viewport: %+v", size[0], size[1], scale, name, panel)
				}
			}
			for _, pair := range [][2]string{{"console", "chat"}, {"chat", "minimap"}} {
				if overlaps(panels[pair[0]], panels[pair[1]]) {
					t.Fatalf("%dx%d scale %.2f default panels overlap: %s/%s", size[0], size[1], scale, pair[0], pair[1])
				}
			}
			centerX, centerY := float32(size[0])/2, float32(size[1])/2
			if layout.FlightConsole.Bounds.contains(centerX, centerY) || layout.Chat.contains(centerX, centerY) {
				t.Fatalf("%dx%d scale %.2f essential panel obscures exact world center", size[0], size[1], scale)
			}
		}
	}
}

func TestPublicProfileKeepsReferenceGeometryAtSupportedSizes(t *testing.T) {
	for _, size := range [][2]int{{1280, 720}, {2560, 1440}} {
		for _, userScale := range []float64{.75, 1, 1.5} {
			profile := layoutFor(size[0], size[1], userScale).Profile
			if got, want := profile.width/profile.height, profileReferenceWidth/profileReferenceHeight; math.Abs(float64(got-want)) > .001 {
				t.Fatalf("%dx%d scale %.2f profile aspect ratio %.3f, want %.3f", size[0], size[1], userScale, got, want)
			}
			close := profileCloseRect(profile)
			if !profile.contains(close.x, close.y) || !profile.contains(close.x+close.width, close.y+close.height) {
				t.Fatalf("%dx%d scale %.2f close control outside profile: profile=%+v close=%+v", size[0], size[1], userScale, profile, close)
			}
			wantInset := profileContentInset * profile.width / profileReferenceWidth
			if got := profile.x + profile.width - (close.x + close.width); math.Abs(float64(got-wantInset)) > .001 {
				t.Fatalf("%dx%d scale %.2f close control right inset %.3f, want %.3f", size[0], size[1], userScale, got, wantInset)
			}
		}
	}
}

func TestSmallViewportRadarRemainsLargeAndInsideConsole(t *testing.T) {
	layout := layoutFor(1280, 720, 1)
	if layout.FlightConsole.Minimap.width < 240 {
		t.Fatalf("small radar diameter %.1f is no longer the console focus", layout.FlightConsole.Minimap.width)
	}
	if !layout.FlightConsole.Bounds.contains(layout.FlightConsole.Minimap.x, layout.FlightConsole.Minimap.y) ||
		!layout.FlightConsole.Bounds.contains(layout.FlightConsole.Minimap.x+layout.FlightConsole.Minimap.width, layout.FlightConsole.Minimap.y+layout.FlightConsole.Minimap.height) {
		t.Fatalf("small radar escaped console: console=%+v radar=%+v", layout.FlightConsole.Bounds, layout.FlightConsole.Minimap)
	}
}

func TestSmallViewportNotificationsStayTopCentered(t *testing.T) {
	layout := layoutFor(1280, 720, 1)
	overlaps := func(a, b rectangle) bool {
		return a.x < b.x+b.width && a.x+a.width > b.x && a.y < b.y+b.height && a.y+a.height > b.y
	}
	center := layout.Notifications.x + layout.Notifications.width/2
	if math.Abs(float64(center-640)) > 4 {
		t.Fatalf("notifications not centered: %.1f", center)
	}
	rects := notificationRects(layout.Notifications, 5)
	if len(rects) == 0 {
		t.Fatal("small viewport has no room for a notification")
	}
	for _, r := range rects {
		if r.y < layout.Notifications.y {
			t.Fatalf("notification above reserved area: %+v", r)
		}
		if overlaps(r, layout.SettingsButton) || overlaps(r, layout.Diagnostics) {
			t.Fatalf("notification overlaps rail or diagnostics: %+v", r)
		}
	}
}

func TestSmallViewportCapsUIScaleWithoutCompoundingTextScale(t *testing.T) {
	normal := layoutFor(1280, 720, 1)
	enlarged := layoutFor(1280, 720, 1.5)
	if enlarged.FlightConsole.Bounds.width != normal.FlightConsole.Bounds.width {
		t.Fatalf("small viewport compounded console scale: normal=%+v enlarged=%+v", normal.FlightConsole.Bounds, enlarged.FlightConsole.Bounds)
	}
	if got := responsiveTextScale(1.4, enlarged.FlightConsole.Bounds.width, 650); got > 1.4 {
		t.Fatalf("automatic layout enlarged text scale to %.2f", got)
	}
	stationRatio := enlarged.Station.width / enlarged.Station.height
	if math.Abs(float64(stationRatio-1120.0/780.0)) > .001 {
		t.Fatalf("small station aspect ratio = %.3f", stationRatio)
	}
}

func TestNotificationTimingUsesElapsedTime(t *testing.T) {
	now := time.Unix(20, 0)
	values := []notification{{Kind: notificationDiscovery, Message: "A", At: now.Add(-5 * time.Second)}, {Kind: notificationShip, Message: "B", At: now.Add(-7 * time.Second)}}
	if got := visibleNotifications(values, now, false); len(got) != 1 || got[0].Message != "A" {
		t.Fatalf("visible = %+v", got)
	}
	if got := visibleNotifications(values, now, true); len(got) != 0 {
		t.Fatalf("reduced visible = %+v", got)
	}
}

func TestDiagnosticsReportUnavailableValuesHonestly(t *testing.T) {
	lines := diagnosticLines(144, time.Millisecond, 2*time.Millisecond, 20*time.Millisecond, 8, 512, 12, "rev-1", "#2 gradual  error 4.00 GU  applied 1.00 GU")
	if lines[3] != "TRAFFIC IN 8 msg / 512 B  OUT unavailable" || lines[5] != "INTEREST server-filtered  GRID unavailable" {
		t.Fatalf("lines = %v", lines)
	}
	if lines[4] != "ENTITIES 12 subscribed  VISIBLE/DRAWN unavailable" || lines[7] != "CORRECTION #2 gradual  error 4.00 GU  applied 1.00 GU" {
		t.Fatalf("truthful lines = %v", lines)
	}
}

func TestDiagnosticsFitEveryRowInsideShortPanel(t *testing.T) {
	height := float32(192)
	count := len(diagnosticLines(144, time.Millisecond, 2*time.Millisecond, 20*time.Millisecond, 8, 512, 12, "rev-1", "arrival ease"))
	step := diagnosticLineStep(height, count)
	if bottom := 12 + float32(count-1)*step + 18; bottom > height {
		t.Fatalf("diagnostic rows end at %.1f outside %.1f panel", bottom, height)
	}
}

func TestRadiationStatusExplainsSafeShieldedAndDamagingStates(t *testing.T) {
	world := session.WorldDefinition{StationX: 100, StationY: 50, SafeZoneRadius: 6000}
	if got := radiationStatus(movement.Point{X: 2100, Y: 50}, world, 0, 0); got != "RADIATION SAFE  ·  4000 GU TO HAZARD" {
		t.Fatalf("safe status = %q", got)
	}
	if got := radiationStatus(movement.Point{X: 6200, Y: 50}, world, 1, 2); got != "RADIATION SHIELDED  1.0 / 2.0" {
		t.Fatalf("shielded status = %q", got)
	}
	if got := radiationStatus(movement.Point{X: 6200, Y: 50}, world, 3, 2); got != "RADIATION HULL DAMAGE  3.0 / 2.0" {
		t.Fatalf("damaging status = %q", got)
	}
}
