package ebitenapp

import (
	"hash/fnv"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/session"
)

const SpaceBackgroundShaderPath = "shaders/space_background.kage"

const (
	backgroundQualityLow    = "low"
	backgroundQualityMedium = "medium"
	backgroundQualityHigh   = "high"
	backgroundTransitionGU  = 750.0
	backgroundPatternSeed   = float32(0.11)
)

type backgroundPalette struct {
	a, b, accent [3]float32
	style        [4]float32
	flair        [4]float32
	seed         float32
}

type backgroundDepthRatios struct {
	cloud [2]float32
	stars [4]float32
}

type backgroundAmbientMotion struct {
	cloud        [4]float32
	stars        [4]float32
	shootingStar [2]float32
}

func spaceBackgroundAmbientMotion() backgroundAmbientMotion {
	return backgroundAmbientMotion{
		cloud:        [4]float32{0.0055, -0.0028, -0.0115, 0.0075},
		stars:        [4]float32{0.65, 1.35, 2.45, 3.80},
		shootingStar: [2]float32{38, 1.6},
	}
}

func spaceBackgroundDepthRatios() backgroundDepthRatios {
	// One game unit is one screen pixel at the connected camera's MVP scale.
	// At starter-ship speed these ratios move medium-detail foreground stars
	// about 20 px/s, the closer cloud bank about 8 px/s, and the far cloud bank
	// about 2 px/s.
	return backgroundDepthRatios{
		cloud: [2]float32{0.00005, 0.00046},
		stars: [4]float32{0.03, 0.09, 0.19, 0.31},
	}
}

func backgroundQualityLevel(value string) float32 {
	switch value {
	case backgroundQualityLow:
		return 0
	case backgroundQualityHigh:
		return 2
	default:
		return 1
	}
}

func nextBackgroundQuality(value string) string {
	switch value {
	case backgroundQualityLow:
		return backgroundQualityMedium
	case backgroundQualityMedium:
		return backgroundQualityHigh
	default:
		return backgroundQualityLow
	}
}

func backgroundPaletteFor(biome session.BiomeDefinition) backgroundPalette {
	// These palettes express the authored MVP biome identities without adding
	// gameplay data or changing biome boundaries. Unknown future biomes still
	// receive a stable, visibly distinct procedural seed.
	switch biome.ID {
	case "safe_belt":
		return backgroundPalette{
			a: [3]float32{0.08, 0.31, 0.56}, b: [3]float32{0.05, 0.58, 0.62}, accent: [3]float32{0.35, 0.80, 0.92},
			style: [4]float32{2.10, 3.60, -0.025, 0.62}, flair: [4]float32{1, 0, 0, 0}, seed: 0.11,
		}
	case "crystal_reach":
		return backgroundPalette{
			a: [3]float32{0.28, 0.15, 0.72}, b: [3]float32{0.05, 0.58, 0.88}, accent: [3]float32{0.77, 0.34, 0.94},
			style: [4]float32{2.85, 5.20, -0.045, 0.74}, flair: [4]float32{0, 1, 0, 0}, seed: 0.37,
		}
	case "ember_expanse":
		return backgroundPalette{
			a: [3]float32{0.78, 0.12, 0.05}, b: [3]float32{0.72, 0.30, 0.04}, accent: [3]float32{1.00, 0.62, 0.16},
			style: [4]float32{1.80, 4.45, 0.045, 1.28}, flair: [4]float32{0, 0, 1, 0}, seed: 0.63,
		}
	case "iron_frontier":
		return backgroundPalette{
			a: [3]float32{0.03, 0.48, 0.23}, b: [3]float32{0.08, 0.24, 0.13}, accent: [3]float32{0.66, 0.88, 0.30},
			style: [4]float32{3.05, 3.25, 0.065, 1.02}, flair: [4]float32{0, 0, 0, 1}, seed: 0.89,
		}
	}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(biome.ID + "\x00" + biome.Background))
	seed := float32(hash.Sum32()%10000) / 10000
	return backgroundPalette{
		a:      [3]float32{0.12 + seed*.24, 0.12, 0.42},
		b:      [3]float32{0.06, 0.22 + seed*.24, 0.38},
		accent: [3]float32{0.42, 0.48, 0.82},
		style:  [4]float32{2.35, 4.10, 0, 0.85},
		seed:   seed,
	}
}

func backgroundPaletteAt(position movement.Point, world session.WorldDefinition, biomes []session.BiomeDefinition) backgroundPalette {
	var blended backgroundPalette
	var total float64
	for _, biome := range biomes {
		distance := distanceToBiome(position, world, biome)
		if distance >= backgroundTransitionGU {
			continue
		}
		proximity := 1 - distance/backgroundTransitionGU
		weight := proximity * proximity * (3 - 2*proximity)
		palette := backgroundPaletteFor(biome)
		for i := range blended.a {
			blended.a[i] += palette.a[i] * float32(weight)
			blended.b[i] += palette.b[i] * float32(weight)
			blended.accent[i] += palette.accent[i] * float32(weight)
		}
		for i := range blended.style {
			blended.style[i] += palette.style[i] * float32(weight)
			blended.flair[i] += palette.flair[i] * float32(weight)
		}
		total += weight
	}
	if total == 0 {
		return backgroundPaletteFor(biomeAt(position, world, biomes))
	}
	for i := range blended.a {
		blended.a[i] /= float32(total)
		blended.b[i] /= float32(total)
		blended.accent[i] /= float32(total)
	}
	for i := range blended.style {
		blended.style[i] /= float32(total)
		blended.flair[i] /= float32(total)
	}
	blended.seed = backgroundPatternSeed
	return blended
}

func distanceToBiome(position movement.Point, world session.WorldDefinition, biome session.BiomeDefinition) float64 {
	dx, dy := position.X-world.StationX, position.Y-world.StationY
	radius := math.Hypot(dx, dy)
	direction := math.Mod(math.Atan2(dy, dx)*180/math.Pi+360, 360)
	delta := math.Mod(direction-biome.DirectionDegrees+540, 360) - 180
	halfArc := biome.ArcDegrees / 2

	if biome.ArcDegrees >= 360 || math.Abs(delta) <= halfArc {
		closestRadius := min(max(radius, biome.MinDistance), biome.MaxDistance)
		return math.Abs(radius - closestRadius)
	}

	boundaryDirection := biome.DirectionDegrees + math.Copysign(halfArc, delta)
	angularDistance := (math.Abs(delta) - halfArc) * math.Pi / 180
	closestRadius := radius * math.Cos(angularDistance)
	closestRadius = min(max(closestRadius, biome.MinDistance), biome.MaxDistance)
	boundaryRadians := boundaryDirection * math.Pi / 180
	closestX := world.StationX + closestRadius*math.Cos(boundaryRadians)
	closestY := world.StationY + closestRadius*math.Sin(boundaryRadians)
	return math.Hypot(position.X-closestX, position.Y-closestY)
}

func (g *game) drawSpaceBackground(screen *ebiten.Image, camera movement.Point, palette backgroundPalette) {
	if !g.settings.SpaceBackground {
		return
	}
	shader := g.assets.shader(SpaceBackgroundShaderPath)
	if shader == nil {
		return
	}
	depth := spaceBackgroundDepthRatios()
	ambient := spaceBackgroundAmbientMotion()
	elapsed := float32(g.effectTime)
	if g.settings.ReducedEffects {
		elapsed = 0
	}
	w, h := screen.Bounds().Dx(), screen.Bounds().Dy()
	op := &ebiten.DrawRectShaderOptions{}
	op.Uniforms = map[string]any{
		"Resolution":         []float32{float32(w), float32(h)},
		"Camera":             []float32{float32(camera.X), float32(camera.Y)},
		"Time":               elapsed,
		"Quality":            backgroundQualityLevel(g.settings.BackgroundQuality),
		"Seed":               backgroundPatternSeed,
		"CloudParallax":      depth.cloud[:],
		"StarParallax":       depth.stars[:],
		"CloudDrift":         ambient.cloud[:],
		"StarDrift":          ambient.stars[:],
		"ShootingStarTiming": ambient.shootingStar[:],
		"NebulaColorA":       palette.a[:],
		"NebulaColorB":       palette.b[:],
		"AccentColor":        palette.accent[:],
		"BiomeStyle":         palette.style[:],
		"BiomeFlair":         palette.flair[:],
	}
	screen.DrawRectShader(w, h, shader, op)
}

func backgroundQualityLabel(value string) string {
	return strings.ToUpper(value)
}
