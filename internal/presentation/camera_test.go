package presentation

import (
	"math"
	"testing"

	"github.com/ignoxx/spaceminer/internal/movement"
)

func TestCameraTransformsAreInverse(t *testing.T) {
	camera := NewCamera(movement.Point{X: 375.25, Y: -81.5}, 2560, 1440)
	want := movement.Point{X: -19.75, Y: 822.125}
	got := camera.ScreenToWorld(camera.WorldToScreen(want))
	if math.Abs(got.X-want.X) > 1e-4 || math.Abs(got.Y-want.Y) > 1e-4 {
		t.Fatalf("round trip = %+v, want %+v", got, want)
	}
}

func TestCameraCentersFollowedPlayer(t *testing.T) {
	camera := NewCamera(movement.Point{X: 900, Y: -400}, 2560, 1440)
	got := camera.WorldToScreen(camera.Center)
	if got != (Point{X: 1280, Y: 720}) {
		t.Fatalf("player screen position = %+v", got)
	}
}

func TestCursorMapsRelativeToMovedPlayer(t *testing.T) {
	camera := NewCamera(movement.Point{X: 900, Y: -400}, 2560, 1440)
	got := camera.ScreenToWorld(Point{X: 1380, Y: 670})
	if got != (movement.Point{X: 1000, Y: -450}) {
		t.Fatalf("cursor world position = %+v", got)
	}
}
