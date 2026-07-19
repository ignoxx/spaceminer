package ebitenapp

import (
	"path/filepath"
	"testing"
	"time"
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
		t.Fatal("left panels moved on ultrawide layout")
	}
	if got := 3440 - int(wide.Minimap.x+wide.Minimap.width); got != 48 {
		t.Fatalf("right anchor = %d", got)
	}
	if wide.Status.width != standard.Status.width {
		t.Fatal("panels stretched on wider display")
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
