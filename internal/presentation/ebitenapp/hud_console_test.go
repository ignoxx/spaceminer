package ebitenapp

import (
	"math"
	"testing"
)

func TestOrbitalConsoleCentersRadarAndStaysBottomAnchored(t *testing.T) {
	for _, viewport := range [][2]int{{1280, 720}, {1506, 947}, {2560, 1440}, {3440, 1440}} {
		layout := layoutFor(viewport[0], viewport[1], 1)
		screenCenter := float32(viewport[0]) / 2
		if got := layout.Console.x + layout.Console.width/2; math.Abs(float64(got-screenCenter)) > .01 {
			t.Fatalf("%dx%d console center %.2f, want %.2f", viewport[0], viewport[1], got, screenCenter)
		}
		if got := layout.Minimap.x + layout.Minimap.width/2; math.Abs(float64(got-screenCenter)) > .01 {
			t.Fatalf("%dx%d radar center %.2f, want %.2f", viewport[0], viewport[1], got, screenCenter)
		}
		bottomMargin := float32(viewport[1]) - (layout.Console.y + layout.Console.height)
		if bottomMargin < 20 || bottomMargin > 48 {
			t.Fatalf("%dx%d console bottom margin %.1f outside edge-anchor range", viewport[0], viewport[1], bottomMargin)
		}
		if layout.Minimap.width < 220 {
			t.Fatalf("%dx%d radar diameter %.1f is not the visual core", viewport[0], viewport[1], layout.Minimap.width)
		}
	}
}

func TestUtilityRailHasFiveStableToggleTargets(t *testing.T) {
	layout := layoutFor(1280, 720, 1)
	rects := []rectangle{
		layout.ChatToggle,
		layout.MinimapToggle,
		layout.MapButton,
		layout.SettingsButton,
		layout.DiagnosticsButton,
	}
	for i, r := range rects {
		if r.width != hudControlSize || r.height != hudControlSize {
			t.Fatalf("control %d = %+v, want %.0f square", i, r, hudControlSize)
		}
		if i > 0 {
			wantY := rects[i-1].y + hudControlSize + hudControlGap
			if r.y != wantY {
				t.Fatalf("control %d y %.1f, want %.1f", i, r.y, wantY)
			}
		}
	}
}

func TestHUDReadoutFractionsClampPresentationValues(t *testing.T) {
	for _, test := range []struct {
		value, maximum float64
		want           float32
	}{
		{value: -1, maximum: 100, want: 0},
		{value: 25, maximum: 100, want: .25},
		{value: 200, maximum: 100, want: 1},
		{value: 10, maximum: 0, want: 0},
	} {
		if got := hudFraction(test.value, test.maximum); got != test.want {
			t.Fatalf("hudFraction(%v,%v)=%.2f, want %.2f", test.value, test.maximum, got, test.want)
		}
	}
}
