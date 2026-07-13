package ebitenapp

import (
	"math"
	"testing"

	"github.com/ignoxx/spaceminer/internal/presentation"
)

func TestShowcaseMotionUsesElapsedSeconds(t *testing.T) {
	object := presentation.FixtureObject{At: presentation.Point{X: 100, Y: 200}, Orbital: true, OrbitX: 20, OrbitY: 10, PeriodSec: 4}
	start := fixturePosition(object, 0)
	quarter := fixturePosition(object, 1)
	if math.Abs(float64(start.X-120)) > .01 || math.Abs(float64(quarter.X-100)) > .01 || math.Abs(float64(quarter.Y-210)) > .01 {
		t.Fatalf("positions start=%+v quarter=%+v", start, quarter)
	}
}

func TestViewportCullingKeepsEveryVisiblePlayer(t *testing.T) {
	players := []presentation.Point{{X: 0, Y: 0}, {X: 1280, Y: 720}, {X: 2560, Y: 1440}, {X: -101, Y: 200}, {X: 2700, Y: 200}}
	visible := 0
	for _, player := range players {
		if visibleInViewport(player, 100, 2560, 1440) {
			visible++
		}
	}
	if visible != 3 {
		t.Fatalf("visible players = %d, want 3", visible)
	}
}

func TestConnectedSceneCannotAcquireShowcaseFixtures(t *testing.T) {
	if presentation.NewConnectedScene().IsShowcase() {
		t.Fatal("connected scene contains deterministic fixture state")
	}
	if !presentation.NewPlaceholderScene(presentation.ShowcaseMode).IsShowcase() {
		t.Fatal("offline scene missing showcase fixture state")
	}
}
