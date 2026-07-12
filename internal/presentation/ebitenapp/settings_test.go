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
	lines := diagnosticLines(144, time.Millisecond, 2*time.Millisecond, 20*time.Millisecond, 8, 512, 12, 10, "rev-1", 3)
	if lines[3] != "TRAFFIC IN 8 msg / 512 B  OUT unavailable" || lines[5] != "INTEREST server-filtered  GRID unavailable" {
		t.Fatalf("lines = %v", lines)
	}
}
