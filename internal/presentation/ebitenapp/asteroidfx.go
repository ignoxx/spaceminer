package ebitenapp

import (
	"hash/fnv"
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/ignoxx/spaceminer/internal/presentation"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

const AsteroidShaderPath = "shaders/asteroid.kage"

var asteroidAssetVariants = [...]string{
	"images/asteroids/asteroid_1.png",
	"images/asteroids/asteroid_2.png",
}

func AsteroidAssetReferences() []string {
	references := make([]string, 0, len(asteroidAssetVariants)*2+1)
	for _, logicalPath := range asteroidAssetVariants {
		references = append(references, logicalPath, normalMapPath(logicalPath))
	}
	return append(references, AsteroidShaderPath)
}

type asteroidPalette struct {
	base, light, rim, shadow, accent [3]float32
	featureMode                      float32
}

type asteroidUniformKey struct {
	familyID, biomeID string
	appearance        uint8
}

type asteroidSurfaceKey struct {
	logicalAsset, familyID, biomeID string
	appearance                      uint8
	base, normal                    *ebiten.Image
	shader                          *ebiten.Shader
}

type beltStone struct {
	offsetX, offsetY float32
	size             float32
	visualHash       uint32
	depth            float32
	kind             beltStoneKind
}

type beltStoneKind uint8

const (
	beltStoneSprite beltStoneKind = iota
)

func stableVisualHash(value string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(value))
	return h.Sum32()
}

func asteroidPaletteFor(familyID, biomeID string) asteroidPalette {
	var palette asteroidPalette
	switch familyID {
	case "crystal":
		palette = asteroidPalette{
			base: [3]float32{0.09, 0.08, 0.27}, light: [3]float32{0.28, 0.64, 0.91},
			rim: [3]float32{0.83, 0.31, 0.96}, shadow: [3]float32{0.015, 0.012, 0.07},
			accent: [3]float32{0.25, 0.95, 1.00}, featureMode: 1,
		}
	case "ember":
		palette = asteroidPalette{
			base: [3]float32{0.115, 0.075, 0.07}, light: [3]float32{0.42, 0.19, 0.09},
			rim: [3]float32{0.90, 0.22, 0.035}, shadow: [3]float32{0.018, 0.009, 0.010},
			accent: [3]float32{1.00, 0.48, 0.045}, featureMode: 2,
		}
	case "iron":
		palette = asteroidPalette{
			base: [3]float32{0.20, 0.24, 0.25}, light: [3]float32{0.68, 0.70, 0.61},
			rim: [3]float32{0.72, 0.46, 0.20}, shadow: [3]float32{0.025, 0.032, 0.035},
			accent: [3]float32{0.72, 0.25, 0.08}, featureMode: 3,
		}
	case "foundation":
		palette = asteroidPalette{
			base: [3]float32{0.31, 0.30, 0.29}, light: [3]float32{0.66, 0.64, 0.58},
			rim: [3]float32{0.18, 0.73, 0.72}, shadow: [3]float32{0.035, 0.038, 0.043},
			accent: [3]float32{0.10, 0.58, 0.54}, featureMode: 0,
		}
	default:
		seed := float32(stableVisualHash(familyID+"\x00"+biomeID)%1000) / 1000
		palette = asteroidPalette{
			base:   [3]float32{0.18 + seed*.18, 0.22 + seed*.08, 0.34 - seed*.10},
			light:  [3]float32{0.42 + seed*.18, 0.58, 0.70 - seed*.12},
			rim:    [3]float32{0.32 + seed*.24, 0.68 - seed*.16, 0.72},
			shadow: [3]float32{0.025, 0.035 + seed*.02, 0.060},
			accent: [3]float32{0.38, 0.72, 0.68}, featureMode: float32(int(seed*4) % 4),
		}
	}

	// Family pattern remains recognizable while the ring supplies a secondary
	// material identity. These are deliberately not simple environment tints.
	switch biomeID {
	case "ion_bloom":
		palette.base = [3]float32{0.075, 0.055, 0.25}
		palette.light = [3]float32{0.20, 0.47, 0.70}
		palette.rim = [3]float32{0.97, 0.27, 0.58}
		palette.shadow = [3]float32{0.012, 0.010, 0.065}
		palette.accent = [3]float32{0.22, 0.94, 1.00}
	case "ashfall_verge":
		palette.base = [3]float32{0.105, 0.095, 0.090}
		palette.light = [3]float32{0.54, 0.49, 0.40}
		palette.rim = [3]float32{0.76, 0.32, 0.10}
		palette.shadow = [3]float32{0.010, 0.008, 0.008}
		palette.accent = [3]float32{0.96, 0.49, 0.12}
	case "verdigris_shoals":
		palette.base = [3]float32{0.055, 0.18, 0.16}
		palette.light = [3]float32{0.20, 0.58, 0.50}
		palette.rim = [3]float32{0.78, 0.51, 0.18}
		palette.shadow = [3]float32{0.012, 0.030, 0.030}
		palette.accent = [3]float32{0.92, 0.65, 0.24}
	case "eventide_halo":
		palette.base = [3]float32{0.105, 0.075, 0.17}
		palette.light = [3]float32{0.55, 0.48, 0.66}
		palette.rim = [3]float32{0.92, 0.78, 0.48}
		palette.shadow = [3]float32{0.012, 0.009, 0.025}
		palette.accent = [3]float32{0.79, 0.70, 1.00}
	}
	return palette
}

func asteroidVisualFor(id, authored string) string {
	return asteroidVisualForHash(stableVisualHash(id), authored)
}

func asteroidVisualForHash(visualHash uint32, authored string) string {
	if authored == "" || strings.HasPrefix(authored, "images/asteroids/asteroid_") {
		return asteroidAssetVariants[visualHash%uint32(len(asteroidAssetVariants))]
	}
	return authored
}

func asteroidDisplaySize(state *spaceminerpb.AsteroidState) float32 {
	if state == nil {
		return 64
	}
	return min(210, max(64, 58+float32(state.GetMaxHp())*1.20))
}

func asteroidHitRadius(state *spaceminerpb.AsteroidState) float64 {
	return float64(max(24, asteroidDisplaySize(state)*0.52))
}

func decorativeBeltStones(state *spaceminerpb.AsteroidState) ([30]beltStone, int) {
	if state == nil || state.GetFieldId() == "" {
		return [30]beltStone{}, 0
	}
	seed := stableVisualHash(state.GetFieldId())
	rockSeed := stableVisualHash(state.GetAsteroidId())
	axis := float64(seed%6283) / 1000
	c, s := float32(math.Cos(axis)), float32(math.Sin(axis))
	nx, ny := -s, c
	stones := [30]beltStone{}
	count := 18 + int(rockSeed%13)
	for i := 0; i < count; i++ {
		mixSeed := rockSeed ^ uint32(i+1)*0x9e3779b9
		// A nonlinear distribution makes several convincing knots with quiet
		// gaps between them, instead of an evenly dotted UI line.
		alongSeed := float32(mixSeed%1000) / 999
		along := 120 + alongSeed*alongSeed*730
		if mixSeed&1 != 0 {
			along *= -1
		}
		across := float32(int((mixSeed/97)%441) - 220)
		depth := float32(0.70) + float32((mixSeed/31)%27)/100
		if (mixSeed/11)%5 == 0 {
			depth = 1.05 + float32((mixSeed/41)%20)/100
		}
		// Every belt body uses the authored asteroid silhouette. The old
		// triangles and quads read as abstract HUD debris rather than a belt.
		// Most remain tiny; occasional medium bodies give the belt rhythm.
		size := float32(7 + (mixSeed/13)%15)
		switch mixSeed % 12 {
		case 9, 10:
			size = float32(22 + (mixSeed/17)%25)
		case 11:
			size = float32(42 + (mixSeed/23)%35)
		}
		stones[i] = beltStone{
			offsetX:    c*along + nx*across,
			offsetY:    s*along + ny*across,
			size:       size,
			visualHash: mixSeed ^ seed,
			depth:      depth,
			kind:       beltStoneSprite,
		}
	}
	return stones, count
}

// asteroidDamageChips derives persistent presentation rubble entirely from
// authoritative HP. It survives aggregated updates and reconnect snapshots,
// then disappears automatically when the server restores the asteroid.
func asteroidDamageChips(state *spaceminerpb.AsteroidState) ([10]beltStone, int) {
	if state == nil || state.GetMaxHp() == 0 || state.GetRemainingHp() >= state.GetMaxHp() {
		return [10]beltStone{}, 0
	}
	damage := 1 - float32(state.GetRemainingHp())/float32(state.GetMaxHp())
	count := min(10, max(1, int(math.Floor(float64(damage*10)))))
	seed := stableVisualHash(state.GetAsteroidId() + "\x00damage")
	size := asteroidDisplaySize(state)
	var chips [10]beltStone
	for i := 0; i < count; i++ {
		h := seed ^ uint32(i+1)*0x85ebca6b
		angle := float64(h%6283) / 1000
		distance := size * (.54 + float32((h/17)%45)/100)
		chips[i] = beltStone{
			offsetX:    float32(math.Cos(angle)) * distance,
			offsetY:    float32(math.Sin(angle)) * distance,
			size:       7 + float32((h/29)%16),
			visualHash: h,
			depth:      .92 + float32((h/47)%17)/100,
			kind:       beltStoneSprite,
		}
	}
	return chips, count
}

// depletedAsteroidStuds are the material thrown free around the coal-black
// residual core. The core itself remains intact and unmistakably exhausted;
// these deterministic bodies persist until the authoritative respawn restores
// full HP, at which point they disappear without extra replicated state.
func depletedAsteroidStuds(state *spaceminerpb.AsteroidState) ([12]beltStone, int) {
	if state == nil || state.GetRemainingHp() != 0 {
		return [12]beltStone{}, 0
	}
	seed := stableVisualHash(state.GetAsteroidId() + "\x00husk")
	size := asteroidDisplaySize(state)
	count := 8 + int(seed%5)
	var fragments [12]beltStone
	for i := 0; i < count; i++ {
		h := seed ^ uint32(i+1)*0xc2b2ae35
		angle := float64(h%6283) / 1000
		distance := size * (.57 + float32((h/19)%42)/100)
		fragments[i] = beltStone{
			offsetX:    float32(math.Cos(angle)) * distance,
			offsetY:    float32(math.Sin(angle)) * distance,
			size:       max(8, size*(.055+float32((h/31)%12)/100)),
			visualHash: h,
			depth:      .90 + float32((h/43)%21)/100,
			kind:       beltStoneSprite,
		}
	}
	return fragments, count
}

func (r *assetRuntime) asteroidShaderUniforms(familyID, biomeID string, appearance float32) map[string]any {
	key := asteroidUniformKey{familyID: familyID, biomeID: biomeID, appearance: uint8(appearance + .5)}
	if uniforms := r.asteroidUniforms[key]; uniforms != nil {
		return uniforms
	}
	palette := asteroidPaletteFor(familyID, biomeID)
	uniforms := map[string]any{
		"BaseColor": palette.base, "LightColor": palette.light,
		"RimColor": palette.rim, "ShadowColor": palette.shadow, "AccentColor": palette.accent,
		"FeatureMode": palette.featureMode, "Appearance": appearance,
	}
	r.asteroidUniforms[key] = uniforms
	return uniforms
}

func (g *game) drawAsteroidSprite(screen *ebiten.Image, at presentation.Point, size float32, authored, familyID, biomeID, visualID string, appearance float32) bool {
	return g.drawAsteroidSpriteHashed(screen, at, size, authored, familyID, biomeID, stableVisualHash(visualID), appearance)
}

func (g *game) drawAsteroidSpriteHashed(screen *ebiten.Image, at presentation.Point, size float32, authored, familyID, biomeID string, visualHash uint32, appearance float32) bool {
	logicalAsset := asteroidVisualForHash(visualHash, authored)
	base := g.assets.image(logicalAsset)
	normal := g.assets.image(normalMapPath(logicalAsset))
	shader := g.assets.shader(AsteroidShaderPath)
	if base == nil || normal == nil || shader == nil {
		return false
	}
	key := asteroidSurfaceKey{
		logicalAsset: logicalAsset, familyID: familyID, biomeID: biomeID,
		appearance: uint8(appearance + .5), base: base, normal: normal, shader: shader,
	}
	surface := g.assets.asteroidSurfaces[key]
	if surface == nil {
		bounds := base.Bounds()
		surface = ebiten.NewImage(bounds.Dx(), bounds.Dy())
		op := &ebiten.DrawRectShaderOptions{}
		op.Images[0], op.Images[1] = base, normal
		op.Uniforms = g.assets.asteroidShaderUniforms(familyID, biomeID, appearance)
		surface.DrawRectShader(bounds.Dx(), bounds.Dy(), shader, op)
		g.assets.asteroidSurfaces[key] = surface
	}
	bounds := surface.Bounds()
	scale := float64(size) / float64(max(bounds.Dx(), bounds.Dy()))
	angle := float64(visualHash%6283) / 1000
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Translate(-float64(bounds.Dx())/2, -float64(bounds.Dy())/2)
	op.GeoM.Rotate(angle)
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(float64(at.X), float64(at.Y))
	screen.DrawImage(surface, op)
	return true
}

func asteroidFloatOffset(state *spaceminerpb.AsteroidState, elapsed float64, reduced bool) (float32, float32) {
	if state == nil || state.GetOrbit() != nil || reduced {
		return 0, 0
	}
	seed := stableVisualHash(state.GetAsteroidId())
	phase := float64(seed%6283) / 1000
	amplitude := 2.2 + float64((seed/17)%25)/10
	return float32(math.Sin(elapsed*.34+phase) * amplitude),
		float32(math.Cos(elapsed*.27+phase*1.37) * amplitude * .62)
}

func drawTargetIndicator(screen *ebiten.Image, at presentation.Point, size float32, elapsed float64, reduced bool, clr color.RGBA) {
	if reduced {
		elapsed = 0
	}
	breath := float32(0.5 + 0.5*math.Sin(elapsed*1.35))
	radius := size*(0.59+breath*0.018) + 5
	alpha := uint8(112 + breath*38)
	clr.A = alpha
	const arc = float32(0.46)
	path := &vector.Path{}
	for i := 0; i < 4; i++ {
		center := float32(i)*math.Pi/2 + math.Pi/4
		start := center - arc/2
		path.MoveTo(at.X+radius*float32(math.Cos(float64(start))), at.Y+radius*float32(math.Sin(float64(start))))
		path.Arc(at.X, at.Y, radius, start, center+arc/2, vector.Clockwise)
	}
	drawOptions := &vector.DrawPathOptions{AntiAlias: true}
	drawOptions.ColorScale.ScaleWithColor(clr)
	vector.StrokePath(screen, path, &vector.StrokeOptions{Width: 2, LineCap: vector.LineCapRound}, drawOptions)
	dot := color.RGBA{R: clr.R, G: clr.G, B: clr.B, A: uint8(145 + breath*45)}
	vector.FillCircle(screen, at.X, at.Y-radius-3, 1.7, dot, true)
}
