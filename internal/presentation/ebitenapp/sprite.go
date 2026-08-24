package ebitenapp

import (
	"image"
	"math"
	"path/filepath"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/ignoxx/spaceminer/internal/session"
)

func ShipAssetReferences(ships []session.ShipDefinition) []string {
	references := make([]string, 0, len(ships)*2+1)
	seen := make(map[string]struct{}, len(ships)*2+1)
	add := func(path string) {
		if path == "" {
			return
		}
		if _, exists := seen[path]; exists {
			return
		}
		seen[path] = struct{}{}
		references = append(references, path)
	}
	for _, ship := range ships {
		add(ship.Visual)
		add(normalMapPath(ship.Visual))
	}
	add(ShipShaderPath)
	return references
}

const (
	spriteSheetFrames = 60
	spriteSheetCols   = 10
	spriteSheetRows   = 6
	spriteFrameWidth  = 256
	spriteFrameHeight = 256
	ShipShaderPath    = "shaders/ship.kage"
	NormalMapSuffix   = "_n"
)

func normalMapPath(logicalAsset string) string {
	if logicalAsset == "" {
		return ""
	}
	ext := filepath.Ext(logicalAsset)
	base := logicalAsset[:len(logicalAsset)-len(ext)]
	return base + NormalMapSuffix + ext
}

// preloadShipSprites pays the decode and GPU-upload cost before the first
// interactive frame. The runtime maps deduplicate shared visuals and retain
// both turntable sheets for the lifetime of the client, so opening or browsing
// the hangar never performs first-use image work.
func (r *assetRuntime) preloadShipSprites(ships []session.ShipDefinition) {
	if r == nil {
		return
	}
	r.shader(ShipShaderPath)
	for _, ship := range ships {
		if ship.Visual == "" {
			continue
		}
		r.rotatingSprite(ship.Visual)
		r.rotatingSprite(normalMapPath(ship.Visual))
	}
}

func shipAssetFor(assetPath string) bool {
	return strings.HasPrefix(assetPath, "images/ships/")
}

type rotatingSprite struct {
	image       *ebiten.Image
	frameWidth  int
	frameHeight int
	frames      int
	cols        int
}

func newRotatingSprite(img *ebiten.Image) *rotatingSprite {
	bounds := img.Bounds()
	frameWidth := bounds.Dx()
	frameHeight := bounds.Dy()
	frames := 1
	cols := 1
	if bounds := img.Bounds(); bounds.Dx()%spriteSheetCols == 0 && bounds.Dy()%spriteSheetRows == 0 {
		frameWidth = bounds.Dx() / spriteSheetCols
		frameHeight = bounds.Dy() / spriteSheetRows
		frames = spriteSheetFrames
		cols = spriteSheetCols
	}
	return &rotatingSprite{
		image:       img,
		frameWidth:  frameWidth,
		frameHeight: frameHeight,
		frames:      frames,
		cols:        cols,
	}
}

func (s *rotatingSprite) Frame(index int) *ebiten.Image {
	if index < 0 || index >= s.frames {
		index = 0
	}
	col := index % s.cols
	row := index / s.cols
	x := col * s.frameWidth
	y := row * s.frameHeight
	return s.image.SubImage(image.Rect(x, y, x+s.frameWidth, y+s.frameHeight)).(*ebiten.Image)
}

func angleToFrame(angle float64) int {
	normalized := math.Mod(angle, 2*math.Pi)
	if normalized < 0 {
		normalized += 2 * math.Pi
	}
	return int(math.Round(normalized/(2*math.Pi)*float64(spriteSheetFrames))) % spriteSheetFrames
}

func shortestAngleDiff(target, current float64) float64 {
	diff := target - current
	for diff > math.Pi {
		diff -= 2 * math.Pi
	}
	for diff < -math.Pi {
		diff += 2 * math.Pi
	}
	return diff
}

func defaultShipUniforms() map[string]any {
	return map[string]any{
		"RecolorOn": float32(1.0),
		// Yellow-green panels -> dark gunmetal plates.
		"MainHueStart":  float32(0.13),
		"MainHueEnd":    float32(0.20),
		"MainHueNew":    float32(0.60),
		"MainBrightNew": float32(0.15),
		"MainValNew":    float32(0.18),
		"MainOn":        float32(1.0),
		// Blue hull -> dark steel blue.
		"SecondHueStart":  float32(0.60),
		"SecondHueEnd":    float32(0.70),
		"SecondHueNew":    float32(0.60),
		"SecondBrightNew": float32(0.28),
		"SecondValNew":    float32(0.26),
		"SecondOn":        float32(1.0),
		// Magenta trim -> muted dark violet.
		"ThirdHueStart":  float32(0.80),
		"ThirdHueEnd":    float32(0.84),
		"ThirdHueNew":    float32(0.76),
		"ThirdBrightNew": float32(0.22),
		"ThirdValNew":    float32(0.30),
		"ThirdOn":        float32(1.0),
		// Red-orange spots -> pulsing hot orange neon.
		"EngineHueStart":  float32(0.02),
		"EngineHueEnd":    float32(0.06),
		"EngineHueNew":    float32(0.055),
		"EngineBrightNew": float32(1.0),
		"EngineValNew":    float32(1.0),
		"EngineOn":        float32(1.0),
		// Green window/marker dots (110-130 deg) -> cyan neon.
		"LightHueStart":  float32(0.306),
		"LightHueEnd":    float32(0.361),
		"LightHueNew":    float32(0.50),
		"LightBrightNew": float32(1.0),
		"LightValNew":    float32(0.85),
		"LightOn":        float32(1.0),
		"OutlineOn":      float32(1.0),
		"NormalMapOn":    float32(1.0),
		"LightAngle":     float32(2.4),
		"LightZ":         float32(0.5),
		"ShadowDarkness": float32(0.6),
		// Cool rim light + neon halo bleed.
		"RimStrength":  float32(0.28),
		"RimColorR":    float32(0.45),
		"RimColorG":    float32(0.65),
		"RimColorB":    float32(1.0),
		"GlowStrength": float32(0.4),
		"GlowRadius":   float32(5.0),
		// Full thrust by default; the ship FX state lowers it when idle.
		"Throttle": float32(1.0),
	}
}
