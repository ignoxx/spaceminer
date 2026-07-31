package ebitenapp

import (
	"image"
	"math"
	"path/filepath"
	"testing"
)

func TestImportedShipTurntablePreservesStableAsymmetricPivot(t *testing.T) {
	root := filepath.Join("..", "..", "..", "assets")
	sheet := decodeTestImage(t, filepath.Join(root, "images", "ships", "ship_025.png"))
	if sheet.Bounds().Dx() != spriteSheetCols*spriteFrameWidth || sheet.Bounds().Dy() != spriteSheetRows*spriteFrameHeight {
		t.Fatalf("ship sheet bounds = %v", sheet.Bounds())
	}
	forward := opaqueFrameBounds(t, sheet, 0)
	reverse := opaqueFrameBounds(t, sheet, spriteSheetFrames/2)
	forwardCenter := float64(forward.Min.X+forward.Max.X) / 2
	reverseCenter := float64(reverse.Min.X+reverse.Max.X) / 2
	if math.Abs(forwardCenter-128) < 8 || math.Abs(reverseCenter-128) < 8 {
		t.Fatalf("asymmetric frames were independently recentered: forward=%v reverse=%v", forward, reverse)
	}
	if math.Abs((forwardCenter+reverseCenter)/2-128) > 1 {
		t.Fatalf("opposite frames do not orbit the shared pivot: centers %.1f and %.1f", forwardCenter, reverseCenter)
	}
}

func TestImportedShipBaseAndNormalSheetsMatch(t *testing.T) {
	root := filepath.Join("..", "..", "..", "assets", "images", "ships")
	for _, id := range []string{"021", "023", "024", "025"} {
		base := decodeTestImage(t, filepath.Join(root, "ship_"+id+".png"))
		normal := decodeTestImage(t, filepath.Join(root, "ship_"+id+"_n.png"))
		if base.Bounds() != normal.Bounds() {
			t.Fatalf("ship %s base bounds %v != normal bounds %v", id, base.Bounds(), normal.Bounds())
		}
	}
}

func opaqueFrameBounds(t *testing.T, sheet image.Image, frame int) image.Rectangle {
	t.Helper()
	col, row := frame%spriteSheetCols, frame/spriteSheetCols
	originX, originY := col*spriteFrameWidth, row*spriteFrameHeight
	result := image.Rectangle{Min: image.Point{X: spriteFrameWidth, Y: spriteFrameHeight}}
	found := false
	for y := 0; y < spriteFrameHeight; y++ {
		for x := 0; x < spriteFrameWidth; x++ {
			_, _, _, alpha := sheet.At(originX+x, originY+y).RGBA()
			if alpha == 0 {
				continue
			}
			found = true
			result.Min.X, result.Min.Y = min(result.Min.X, x), min(result.Min.Y, y)
			result.Max.X, result.Max.Y = max(result.Max.X, x+1), max(result.Max.Y, y+1)
		}
	}
	if !found {
		t.Fatalf("frame %d has no opaque pixels", frame)
	}
	return result
}
