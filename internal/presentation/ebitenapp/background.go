package ebitenapp

import (
	"hash/fnv"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/session"
)

const (
	SpaceBackgroundShaderPath = "shaders/space_background.kage"
	WorldVignetteShaderPath   = "shaders/world_vignette.kage"
)

const (
	backgroundQualityLow    = "low"
	backgroundQualityMedium = "medium"
	backgroundQualityHigh   = "high"
	backgroundTransitionGU  = 750.0
	backgroundDarkCoreGU    = 150.0
	backgroundPatternSeed   = float32(0.11)
)

type backgroundPalette struct {
	a, b, accent [3]float32
	style        [4]float32
	flair        [4]float32
	seed         float32
}

type backgroundTransition struct {
	palette          backgroundPalette
	environmentAlpha float32
	ftlIntensity     float32
	travelDirection  [2]float32
}

type backgroundDepthRatios struct {
	cloud      [2]float32
	stars      [4]float32
	foreground float32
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
		cloud:      [2]float32{0.00005, 0.00046},
		stars:      [4]float32{0.03, 0.09, 0.19, 0.31},
		foreground: 0.58,
	}
}

type backgroundLandmarks struct {
	safe, crystal, ember, iron [4]float32
}

func spaceBackgroundLandmarks() backgroundLandmarks {
	// xy = unique normalized viewport anchor, z = deep parallax, w = scale.
	// These are finite positions: sustained travel carries each body fully out
	// of view instead of wrapping it back into the sky.
	return backgroundLandmarks{
		safe:    [4]float32{0.46, -0.19, 0.000018, 0.78},
		crystal: [4]float32{-0.48, 0.14, 0.000021, 0.70},
		ember:   [4]float32{0.53, 0.20, 0.000024, 0.62},
		iron:    [4]float32{-0.40, -0.24, 0.000020, 0.68},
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
	return backgroundPaletteFor(biomeAt(position, world, biomes))
}

func backgroundTransitionAt(position, velocity movement.Point, world session.WorldDefinition, biomes []session.BiomeDefinition) backgroundTransition {
	result := backgroundTransition{
		palette:          backgroundPaletteAt(position, world, biomes),
		environmentAlpha: 1,
	}
	dx, dy := position.X-world.StationX, position.Y-world.StationY
	radius := math.Hypot(dx, dy)
	nearest := math.MaxFloat64
	for _, biome := range biomes {
		for _, boundary := range [...]float64{biome.MinDistance, biome.MaxDistance} {
			if boundary <= 0 || boundary >= 999999999 {
				continue
			}
			nearest = min(nearest, math.Abs(radius-boundary))
		}
	}
	if nearest < backgroundTransitionGU {
		if nearest <= backgroundDarkCoreGU {
			result.environmentAlpha = 0
		} else {
			t := float32((nearest - backgroundDarkCoreGU) / (backgroundTransitionGU - backgroundDarkCoreGU))
			result.environmentAlpha = t * t * (3 - 2*t)
		}
		result.ftlIntensity = 1 - result.environmentAlpha
	}
	speed := math.Hypot(velocity.X, velocity.Y)
	if speed > 0.01 {
		result.travelDirection = [2]float32{float32(velocity.X / speed), float32(velocity.Y / speed)}
	}
	return result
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

func (g *game) drawSpaceBackground(screen *ebiten.Image, camera movement.Point, transition backgroundTransition) {
	if !g.settings.SpaceBackground {
		return
	}
	shader := g.assets.shader(SpaceBackgroundShaderPath)
	if shader == nil {
		return
	}
	depth := spaceBackgroundDepthRatios()
	landmarks := spaceBackgroundLandmarks()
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
		"ForegroundParallax": depth.foreground,
		"CloudDrift":         ambient.cloud[:],
		"StarDrift":          ambient.stars[:],
		"ShootingStarTiming": ambient.shootingStar[:],
		"NebulaColorA":       transition.palette.a[:],
		"NebulaColorB":       transition.palette.b[:],
		"AccentColor":        transition.palette.accent[:],
		"BiomeStyle":         transition.palette.style[:],
		"BiomeFlair":         transition.palette.flair[:],
		"EnvironmentAlpha":   transition.environmentAlpha,
		"FTLIntensity":       transition.ftlIntensity,
		"TravelDirection":    transition.travelDirection[:],
		"SafeLandmark":       landmarks.safe[:],
		"CrystalLandmark":    landmarks.crystal[:],
		"EmberLandmark":      landmarks.ember[:],
		"IronLandmark":       landmarks.iron[:],
	}
	screen.DrawRectShader(w, h, shader, op)
}

func (g *game) drawWorldVignette(screen *ebiten.Image) {
	shader := g.assets.shader(WorldVignetteShaderPath)
	if shader == nil {
		return
	}
	w, h := screen.Bounds().Dx(), screen.Bounds().Dy()
	op := &ebiten.DrawRectShaderOptions{Uniforms: map[string]any{
		"Resolution": []float32{float32(w), float32(h)},
	}}
	screen.DrawRectShader(w, h, shader, op)
}

func backgroundQualityLabel(value string) string {
	return strings.ToUpper(value)
}
