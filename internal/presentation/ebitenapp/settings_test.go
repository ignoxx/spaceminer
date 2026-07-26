package ebitenapp

import (
	"math"
	"path/filepath"
	"testing"
	"time"

	text "github.com/hajimehoshi/ebiten/v2/text/v2"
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
	if standard.Status.x != wide.Status.x || standard.Chat.x != wide.Chat.x {
		if standard.Chat.x != wide.Chat.x {
			t.Fatal("chat moved away from its edge anchor on ultrawide layout")
		}
	}
	if got := (wide.Status.x + wide.Minimap.x + wide.Minimap.width) / 2; math.Abs(float64(got-1720)) > .001 {
		t.Fatalf("bottom console center = %.1f, want 1720", got)
	}
	if got := 3440 - int(wide.MapButton.x+wide.MapButton.width); got != 48 {
		t.Fatalf("utility rail right anchor = %d", got)
	}
}

func TestFlightConsoleIsBottomCenteredAndUtilityControlsAreFortyFourPixels(t *testing.T) {
	for _, size := range [][2]int{{1280, 720}, {1506, 947}, {2560, 1440}, {3440, 1440}} {
		layout := layoutFor(size[0], size[1], 1)
		clusterLeft := layout.Status.x
		clusterRight := layout.Minimap.x + layout.Minimap.width
		if got := (clusterLeft + clusterRight) / 2; math.Abs(float64(got-float32(size[0])/2)) > .001 {
			t.Fatalf("%dx%d console center %.1f, want %.1f", size[0], size[1], got, float32(size[0])/2)
		}
		if gap := layout.Minimap.x - (layout.Status.x + layout.Status.width); gap != 12 {
			t.Fatalf("%dx%d status/radar gap %.1f, want 12", size[0], size[1], gap)
		}
		for name, control := range map[string]rectangle{
			"chat": layout.ChatToggle, "radar": layout.MinimapToggle, "map": layout.MapButton,
			"settings": layout.SettingsButton, "controls": layout.ControlsButton,
		} {
			if control.width != 44 || control.height != 44 {
				t.Fatalf("%dx%d %s control = %+v, want 44px square", size[0], size[1], name, control)
			}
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
	delete(settings.Panels, "minimap")
	settings.normalize()
	if !panelExpanded(settings, "minimap") {
		t.Fatal("older settings did not acquire the default radar mode")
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
				"status": layout.Status, "chat": layout.Chat, "minimap": layout.Minimap,
				"map": layout.Map, "diagnostics": layout.Diagnostics, "station": layout.Station,
				"profile": layout.Profile, "controls": layout.Controls, "notifications": layout.Notifications,
			}
			for name, panel := range panels {
				if panel.x < 0 || panel.y < 0 || panel.width <= 0 || panel.height <= 0 ||
					panel.x+panel.width > float32(size[0]) || panel.y+panel.height > float32(size[1]) {
					t.Fatalf("%dx%d scale %.2f %s outside viewport: %+v", size[0], size[1], scale, name, panel)
				}
			}
			for _, pair := range [][2]string{{"status", "chat"}, {"status", "minimap"}, {"chat", "minimap"}} {
				if overlaps(panels[pair[0]], panels[pair[1]]) {
					t.Fatalf("%dx%d scale %.2f default panels overlap: %s/%s", size[0], size[1], scale, pair[0], pair[1])
				}
			}
			worldCenter := rectangle{x: float32(size[0])/2 - 60, y: float32(size[1])/2 - 40, width: 120, height: 80}
			for _, name := range []string{"status", "chat", "minimap"} {
				if overlaps(worldCenter, panels[name]) {
					t.Fatalf("%dx%d scale %.2f %s obscures minimum world center: %+v", size[0], size[1], scale, name, panels[name])
				}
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

func TestSmallViewportMinimapLegendFitsRenderedPanelWidth(t *testing.T) {
	layout := layoutFor(1280, 720, 1)
	scale := .95 * responsiveTextScale(1, layout.Minimap.width, 360)
	lines := minimapLegendLines(true, layout.Minimap.width-32, scale)
	if len(lines) < 2 {
		t.Fatalf("small colorblind legend was not wrapped: %q", lines)
	}
	for _, line := range lines {
		width, _ := text.Measure(line, activeFontRuntime.face(scale), 0)
		if width > float64(layout.Minimap.width-32) {
			t.Fatalf("legend line %q width %.1f exceeds panel content width %.1f", line, width, layout.Minimap.width-32)
		}
	}
}

func TestSmallViewportNotificationsStayBetweenMinimapAndDiagnostics(t *testing.T) {
	layout := layoutFor(1280, 720, 1)
	overlaps := func(a, b rectangle) bool {
		return a.x < b.x+b.width && a.x+a.width > b.x && a.y < b.y+b.height && a.y+a.height > b.y
	}
	rects := notificationRects(layout.Notifications, 5)
	if len(rects) == 0 {
		t.Fatal("small viewport has no room for a notification")
	}
	for _, r := range rects {
		if r.x < layout.Notifications.x || r.y < layout.Notifications.y ||
			r.x+r.width > layout.Notifications.x+layout.Notifications.width ||
			r.y+r.height > layout.Notifications.y+layout.Notifications.height {
			t.Fatalf("notification outside reserved area: notification=%+v area=%+v", r, layout.Notifications)
		}
		if overlaps(r, layout.Minimap) || overlaps(r, layout.Diagnostics) {
			t.Fatalf("notification overlaps minimap or diagnostics: %+v", r)
		}
	}
}

func TestSmallViewportCapsUIScaleWithoutCompoundingTextScale(t *testing.T) {
	normal := layoutFor(1280, 720, 1)
	enlarged := layoutFor(1280, 720, 1.5)
	if enlarged.Status.width != normal.Status.width || enlarged.Chat.width != normal.Chat.width {
		t.Fatalf("small viewport compounded UI scale: normal=%+v/%+v enlarged=%+v/%+v", normal.Status, normal.Chat, enlarged.Status, enlarged.Chat)
	}
	if got := responsiveTextScale(1.4, enlarged.Status.width, 650); got > 1.4 {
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
