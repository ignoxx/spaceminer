package ebitenapp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestStationShaderAndPairedAssetsLoad(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "..", "assets", StationShaderPath))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ebiten.NewShader(source); err != nil {
		t.Fatalf("compile station shader: %v", err)
	}
	for _, name := range []string{"station_003.png", "station_003_n.png"} {
		if _, err := os.Stat(filepath.Join("..", "..", "..", "assets", "images", "stations", name)); err != nil {
			t.Fatalf("station asset %s: %v", name, err)
		}
	}
}

func TestStationFrameAtUsesSlowDeterministicTurntable(t *testing.T) {
	tests := []struct {
		time float64
		want int
	}{
		{time: 0, want: 0},
		{time: stationRotationPeriod / spriteSheetFrames, want: 1},
		{time: stationRotationPeriod / 2, want: spriteSheetFrames / 2},
		{time: stationRotationPeriod, want: 0},
		{time: -stationRotationPeriod / spriteSheetFrames, want: spriteSheetFrames - 1},
	}
	for _, test := range tests {
		if got := stationFrameAt(test.time); got != test.want {
			t.Errorf("stationFrameAt(%v) = %d, want %d", test.time, got, test.want)
		}
	}
}

func TestStationFloatIsSubtleAndCanBeReduced(t *testing.T) {
	for i := 0; i < 500; i++ {
		x, y := stationFloatOffset(float64(i)/10, false)
		if x < -1.36 || x > 1.36 || y < -.81 || y > .81 {
			t.Fatalf("station float escaped subtle bounds at %d: %v, %v", i, x, y)
		}
	}
	if x, y := stationFloatOffset(12, true); x != 0 || y != 0 {
		t.Fatalf("reduced effects station float = %v, %v; want zero", x, y)
	}
}
