package ebitenapp

import (
	"image/color"
	"math"
	"testing"
)

func TestOrbitalConsoleCentersRadarAndStaysBottomAnchored(t *testing.T) {
	for _, viewport := range [][2]int{{1280, 720}, {1506, 947}, {2560, 1440}, {3440, 1440}} {
		layout := layoutFor(viewport[0], viewport[1], 1)
		screenCenter := float32(viewport[0]) / 2
		if got := layout.FlightConsole.Bounds.x + layout.FlightConsole.Bounds.width/2; math.Abs(float64(got-screenCenter)) > .01 {
			t.Fatalf("%dx%d console center %.2f, want %.2f", viewport[0], viewport[1], got, screenCenter)
		}
		if got := layout.FlightConsole.Minimap.x + layout.FlightConsole.Minimap.width/2; math.Abs(float64(got-screenCenter)) > .01 {
			t.Fatalf("%dx%d radar center %.2f, want %.2f", viewport[0], viewport[1], got, screenCenter)
		}
		bottomMargin := float32(viewport[1]) - (layout.FlightConsole.Bounds.y + layout.FlightConsole.Bounds.height)
		if bottomMargin < 20 || bottomMargin > 48 {
			t.Fatalf("%dx%d console bottom margin %.1f outside edge-anchor range", viewport[0], viewport[1], bottomMargin)
		}
		if layout.FlightConsole.Minimap.width < 220 {
			t.Fatalf("%dx%d radar diameter %.1f is not the visual core", viewport[0], viewport[1], layout.FlightConsole.Minimap.width)
		}
		console := layout.FlightConsole
		contains := func(parent, child rectangle) bool {
			return parent.contains(child.x, child.y) && parent.contains(child.x+child.width, child.y+child.height)
		}
		if !contains(console.Bounds, console.Minimap) {
			t.Fatalf("%dx%d minimap escaped composed console bounds: %+v", viewport[0], viewport[1], console)
		}
		if console.Bounds.height >= 330 {
			t.Fatalf("%dx%d compact console height %.1f retained the old footprint", viewport[0], viewport[1], console.Bounds.height)
		}
	}
}

func TestUtilityRailHasFourStableToggleTargetsWithoutRadarToggle(t *testing.T) {
	layout := layoutFor(1280, 720, 1)
	rects := []rectangle{
		layout.ChatToggle,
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

func TestCurvedMetricTextKeepsLowerQuadrantsReadingLeftToRight(t *testing.T) {
	if got := curvedTextDirection(float32(-math.Pi / 4)); got != 1 {
		t.Fatalf("upper-right curved text direction = %.0f, want +1", got)
	}
	if got := curvedTextDirection(float32(math.Pi / 4)); got != -1 {
		t.Fatalf("lower-right curved text direction = %.0f, want -1", got)
	}
	if got := curvedTextDirection(float32(math.Pi * .75)); got != -1 {
		t.Fatalf("lower-left curved text direction = %.0f, want -1", got)
	}
}

func TestMetricTrackUsesADeepVersionOfEachMetricAccent(t *testing.T) {
	for _, accent := range []color.RGBA{
		{R: 72, G: 224, B: 226, A: 255},
		{R: 255, G: 151, B: 49, A: 255},
		{R: 222, G: 117, B: 244, A: 255},
	} {
		track := metricTrackColor(accent)
		if track.R >= accent.R || track.G >= accent.G || track.B >= accent.B || track.A == 0 {
			t.Fatalf("track %+v is not a dark visible version of accent %+v", track, accent)
		}
	}
}

func TestFlightMetricPulseTracksChangeDirectionAndFades(t *testing.T) {
	g := &game{}
	if frames := g.flightMetricPulseFrames([4]float32{.5, .5, .5, .5}); frames[0].strength != 0 {
		t.Fatal("initial metric sample triggered a pulse")
	}
	g.effectTime = .2
	frames := g.flightMetricPulseFrames([4]float32{.8, .5, .5, .5})
	if frames[0].direction != 1 || frames[0].phase != 0 || frames[0].strength != 1 {
		t.Fatalf("increase pulse = %+v, want forward full-strength pulse", frames[0])
	}
	g.effectTime = .52
	frames = g.flightMetricPulseFrames([4]float32{.8, .5, .5, .5})
	if frames[0].strength <= 0 || frames[0].strength >= 1 {
		t.Fatalf("mid-flight pulse strength = %.2f, want a fading pulse", frames[0].strength)
	}
	g.effectTime = 1
	frames = g.flightMetricPulseFrames([4]float32{.8, .5, .5, .5})
	if frames[0].strength != 0 {
		t.Fatal("expired metric pulse remained visible")
	}
	g.effectTime = 1.1
	frames = g.flightMetricPulseFrames([4]float32{.2, .5, .5, .5})
	if frames[0].direction != -1 || frames[0].phase != 0 {
		t.Fatalf("decrease pulse = %+v, want reverse pulse", frames[0])
	}
}

func TestFlightMetricDisplayEasesThroughRapidTargetUpdates(t *testing.T) {
	g := &game{}
	initial := g.flightMetricPulseFrames([4]float32{.2, .5, .5, .5})
	if initial[0].fraction != .2 {
		t.Fatalf("initial displayed fraction = %.3f, want .2", initial[0].fraction)
	}

	g.effectTime = .02
	first := g.flightMetricPulseFrames([4]float32{.8, .5, .5, .5})
	if first[0].fraction <= .2 || first[0].fraction >= .8 {
		t.Fatalf("first eased fraction = %.3f, want a value between target endpoints", first[0].fraction)
	}

	g.effectTime = .04
	second := g.flightMetricPulseFrames([4]float32{.6, .5, .5, .5})
	if second[0].fraction <= first[0].fraction || second[0].fraction >= .8 {
		t.Fatalf("rapid update fraction changed discontinuously: first=%.3f second=%.3f", first[0].fraction, second[0].fraction)
	}
	if second[0].strength <= 0 {
		t.Fatal("rapid target update unexpectedly removed the active pulse")
	}
}
