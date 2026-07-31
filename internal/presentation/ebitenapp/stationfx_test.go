package ebitenapp

import (
	"image/png"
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
	for _, name := range []string{"station_003_static.png", "station_003_static_n.png"} {
		path := filepath.Join("..", "..", "..", "assets", "images", "stations", name)
		file, err := os.Open(path)
		if err != nil {
			t.Fatalf("station asset %s: %v", name, err)
		}
		config, err := png.DecodeConfig(file)
		_ = file.Close()
		if err != nil {
			t.Fatalf("decode station asset %s: %v", name, err)
		}
		if config.Width != 1024 || config.Height != 1024 {
			t.Fatalf("station asset %s is %dx%d, want sharp 1024x1024 fixed frame", name, config.Width, config.Height)
		}
	}
}

func TestStationUsesOneFixedAuthoredFrame(t *testing.T) {
	for _, effectTime := range []float64{-100, 0, 1, 48, 96, 1e6} {
		if got := stationFrameAt(effectTime); got != stationDisplayFrame {
			t.Errorf("stationFrameAt(%v) = %d, want fixed frame %d", effectTime, got, stationDisplayFrame)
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
