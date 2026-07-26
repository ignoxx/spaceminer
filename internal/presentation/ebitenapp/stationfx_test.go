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
	for _, name := range []string{"central.png", "central_n.png"} {
		if _, err := os.Stat(filepath.Join("..", "..", "..", "assets", "images", "stations", name)); err != nil {
			t.Fatalf("station asset %s: %v", name, err)
		}
	}
}
