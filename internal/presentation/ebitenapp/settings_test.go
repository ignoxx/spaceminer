package ebitenapp

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSettingsRoundTripAndNormalize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "settings.json")
	want := DefaultSettings()
	// Runtime scale overrides are intentionally not player settings.
	want.UIScale = 1.25
	want.TextScale = 1.1
	want.Bindings["mine"] = "M"
	if err := SaveSettings(path, want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "ui_scale") || strings.Contains(string(data), "text_scale") {
		t.Fatalf("retired scale feature remained in persisted settings: %s", data)
	}
	got, err := LoadSettings(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.UIScale != 1 || got.TextScale != 1 || got.Bindings["mine"] != "M" {
		t.Fatalf("loaded settings = %+v", got)
	}
}

func TestRetiredPlayerScalesNormalizeToAuthoredPresentation(t *testing.T) {
	settings := DefaultSettings()
	settings.UIScale, settings.TextScale = 1.5, .85
	settings.normalize()
	if settings.UIScale != 1 || settings.TextScale != 1 {
		t.Fatalf("retired scales survived normalization: UI %.2f text %.2f", settings.UIScale, settings.TextScale)
	}
	if _, ok := settingsSliderSpecFor("ui_scale"); ok {
		t.Fatal("retired UI scale still exposed a slider specification")
	}
	if _, ok := settingsSliderSpecFor("text_scale"); ok {
		t.Fatal("retired text scale still exposed a slider specification")
	}
}

func TestGalleryToggleAnimatesWithoutChangingGeometry(t *testing.T) {
	bounds := rectangle{x: 10, y: 20, width: 46, height: 20}
	trackOff, knobOff := galleryToggleGeometry(bounds, 0)
	trackMid, knobMid := galleryToggleGeometry(bounds, .5)
	trackOn, knobOn := galleryToggleGeometry(bounds, 1)
	if trackOff != trackMid || trackMid != trackOn {
		t.Fatalf("toggle track changed during animation: off=%+v mid=%+v on=%+v", trackOff, trackMid, trackOn)
	}
	if knobOff.width != knobMid.width || knobMid.width != knobOn.width || knobOff.height != knobOn.height {
		t.Fatalf("toggle knob resized during animation: off=%+v mid=%+v on=%+v", knobOff, knobMid, knobOn)
	}
	if !(knobOff.x < knobMid.x && knobMid.x < knobOn.x) {
		t.Fatalf("toggle knob did not travel horizontally: off=%+v mid=%+v on=%+v", knobOff, knobMid, knobOn)
	}

	base := time.Unix(10, 0)
	g := &game{galleryMotion: map[string]galleryMotionValue{"switch": {value: 0, updated: base}}}
	progress := g.galleryAnimate("switch", 1, 160*time.Millisecond, base.Add(20*time.Millisecond))
	if progress <= 0 || progress >= 1 {
		t.Fatalf("toggle animation skipped its transition: %.3f", progress)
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
	track := settingsSliderTrack(layout.Rows["volume"])
	if err := g.updatePointer(time.Unix(1, 0), int(track.x), int(track.y), true, true); err != nil {
		t.Fatal(err)
	}
	if g.settingsSlider != "volume" || g.settings.MasterVolume != 0 {
		t.Fatalf("slider start = %q, volume %.2f; want volume/0", g.settingsSlider, g.settings.MasterVolume)
	}
	if err := g.updatePointer(time.Unix(1, 0), int(track.x+track.width/2), int(track.y), false, true); err != nil {
		t.Fatal(err)
	}
	if g.settings.MasterVolume < .49 || g.settings.MasterVolume > .51 {
		t.Fatalf("held slider volume = %.2f, want ~.50", g.settings.MasterVolume)
	}
	if err := g.updatePointer(time.Unix(1, 0), int(track.x+track.width/2), int(track.y), false, false); err != nil {
		t.Fatal(err)
	}
	if g.settingsSlider != "" {
		t.Fatalf("slider remained active after release: %q", g.settingsSlider)
	}
	if g.bindingFeedback != "" {
		t.Fatalf("volume slider leaked feedback into command keys: %q", g.bindingFeedback)
	}
}

func TestSettingsQualitySegmentsSelectTheirOwnValue(t *testing.T) {
	g := &game{settings: DefaultSettings(), settingsOpen: true, width: 1280, height: 720}
	layout := settingsPanelLayout(layoutFor(g.width, g.height, g.settings.UIScale).Map)
	control := settingsQualityControl(layout.Rows["quality"])
	wants := []string{backgroundQualityLow, backgroundQualityMedium, backgroundQualityHigh}
	for index, want := range wants {
		x := control.x + (float32(index)+.5)*control.width/3
		g.handleSettingsClick(x, control.y+control.height/2, layoutFor(g.width, g.height, g.settings.UIScale))
		if g.settings.BackgroundQuality != want {
			t.Fatalf("segment %d selected %q, want %q", index, g.settings.BackgroundQuality, want)
		}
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
	if standard.Flight.ChatCollapsed.x != wide.Flight.ChatCollapsed.x {
		t.Fatal("chat moved away from its edge anchor on ultrawide layout")
	}
	if got := wide.Flight.Dock.x + wide.Flight.Dock.width/2; math.Abs(float64(got-1720)) > .001 {
		t.Fatalf("bottom dock center = %.1f, want 1720", got)
	}
	if got := wide.Flight.SettingsButton.x + wide.Flight.SettingsButton.width; got > 3440 || got < 3440-92 {
		t.Fatalf("settings right anchor = %.1f, want near 3440", got)
	}
	if got := wide.Notifications.x + wide.Notifications.width/2; math.Abs(float64(got-float32(3440)/2)) > 2 {
		t.Fatalf("notifications not top-centered on ultrawide: center=%.1f", got)
	}
}

func TestAdaptiveDockIsBottomCenteredAndFlightActionsAreEdgeAnchored(t *testing.T) {
	for _, size := range [][2]int{{1280, 720}, {1506, 947}, {2560, 1440}, {3440, 1440}} {
		layout := layoutFor(size[0], size[1], 1)
		if got := layout.Flight.Dock.x + layout.Flight.Dock.width/2; math.Abs(float64(got-float32(size[0])/2)) > .001 {
			t.Fatalf("%dx%d dock center %.1f, want %.1f", size[0], size[1], got, float32(size[0])/2)
		}
		if layout.Flight.MapButton.width <= 0 || layout.Flight.MapButton.height <= 0 || layout.Flight.SettingsButton.width <= 0 {
			t.Fatalf("%dx%d action buttons missing: map=%+v settings=%+v", size[0], size[1], layout.Flight.MapButton, layout.Flight.SettingsButton)
		}
		if layout.Flight.Dock.y+layout.Flight.Dock.height > float32(size[1]) || layout.Flight.ChatCollapsed.y+layout.Flight.ChatCollapsed.height > float32(size[1]) {
			t.Fatalf("%dx%d bottom chrome escaped viewport", size[0], size[1])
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

func TestSettingsLayoutExposesAuthoredCardsAndBindings(t *testing.T) {
	layout := settingsPanelLayout(layoutFor(1280, 720, 1).Map)
	for _, action := range []string{"vsync", "background", "reduced", "quality", "volume", "lock_heading", "mine", "world_map"} {
		row, ok := layout.Rows[action]
		if !ok || !layout.Panel.contains(row.x, row.y) || !layout.Panel.contains(row.x+row.width, row.y+row.height) {
			t.Fatalf("%s row missing or outside settings panel: %+v", action, row)
		}
	}
}

func TestSettingsRowsStayInsideTheirCards(t *testing.T) {
	for _, size := range [][2]int{{1280, 720}, {1600, 900}, {2560, 1440}} {
		for _, userScale := range []float64{.75, 1, 1.5} {
			layout := settingsPanelLayout(layoutFor(size[0], size[1], userScale).Map)
			cards := map[string]rectangle{
				"world":    layout.World,
				"audio":    layout.Audio,
				"bindings": layout.KeyBindings,
			}
			groups := map[string][]string{
				"world":    {"vsync", "background", "quality", "reduced"},
				"audio":    {"volume"},
				"bindings": {"lock_heading", "mine", "world_map", "cancel_autopilot", "station", "settings", "controls"},
			}
			for cardName, names := range groups {
				card := cards[cardName]
				for _, name := range names {
					row := layout.Rows[name]
					if row.x < card.x || row.y < card.y || row.x+row.width > card.x+card.width || row.y+row.height > card.y+card.height {
						t.Fatalf("%dx%d scale %.2f %s row escaped %s card: row=%+v card=%+v", size[0], size[1], userScale, name, cardName, row, card)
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
				"dock": layout.Flight.Dock, "risk": layout.Flight.Risk, "chat": layout.Flight.ChatCollapsed,
				"map-button": layout.Flight.MapButton, "settings-button": layout.Flight.SettingsButton, "radar": layout.Flight.DebugRadar,
				"map": layout.Map, "station": layout.Station,
				"profile": layout.Profile, "controls": layout.Controls, "notifications": layout.Notifications,
			}
			for name, panel := range panels {
				if panel.x < 0 || panel.y < 0 || panel.width <= 0 || panel.height <= 0 ||
					panel.x+panel.width > float32(size[0]) || panel.y+panel.height > float32(size[1]) {
					t.Fatalf("%dx%d scale %.2f %s outside viewport: %+v", size[0], size[1], scale, name, panel)
				}
			}
			for _, pair := range [][2]string{{"dock", "chat"}, {"dock", "map-button"}, {"map-button", "settings-button"}} {
				if overlaps(panels[pair[0]], panels[pair[1]]) {
					t.Fatalf("%dx%d scale %.2f default panels overlap: %s/%s", size[0], size[1], scale, pair[0], pair[1])
				}
			}
			centerX, centerY := float32(size[0])/2, float32(size[1])/2
			if layout.Flight.Dock.contains(centerX, centerY) || layout.Flight.ChatCollapsed.contains(centerX, centerY) {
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
		if overlaps(r, layout.Flight.SettingsButton) {
			t.Fatalf("notification overlaps settings action: %+v", r)
		}
	}
}

func TestSmallViewportCapsUIScaleWithoutCompoundingTextScale(t *testing.T) {
	normal := layoutFor(1280, 720, 1)
	enlarged := layoutFor(1280, 720, 1.5)
	if enlarged.Flight.Dock.width != normal.Flight.Dock.width {
		t.Fatalf("small viewport compounded dock scale: normal=%+v enlarged=%+v", normal.Flight.Dock, enlarged.Flight.Dock)
	}
	if got := responsiveTextScale(1.4, enlarged.Flight.Dock.width, 650); got > 1.4 {
		t.Fatalf("automatic layout enlarged text scale to %.2f", got)
	}
	stationRatio := enlarged.Station.width / enlarged.Station.height
	if math.Abs(float64(stationRatio-1080.0/690.0)) > .001 {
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
