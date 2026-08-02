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
	SpaceForegroundShaderPath = "shaders/space_foreground.kage"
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
	mode         float32
	seed         float32
}

func spaceForegroundParallax() float32 { return .84 }

type backgroundTransition struct {
	palette          backgroundPalette
	environmentAlpha float32
	ftlIntensity     float32
	travelDirection  [2]float32
	flow             float32
}

func mixBackgroundPalettes(from, to backgroundPalette, amount float32) backgroundPalette {
	amount = min(1, max(0, amount))
	result := from
	for i := range result.a {
		result.a[i] = from.a[i] + (to.a[i]-from.a[i])*amount
		result.b[i] = from.b[i] + (to.b[i]-from.b[i])*amount
		result.accent[i] = from.accent[i] + (to.accent[i]-from.accent[i])*amount
	}
	for i := range result.style {
		result.style[i] = from.style[i] + (to.style[i]-from.style[i])*amount
	}
	// BiomeMode selects discrete authored grammar and landmark functions. It
	// changes only at the dark center of the corridor, where the environment is
	// fully hidden, while all cloud inputs above remain continuously blended.
	if amount >= .5 {
		result.mode = to.mode
	}
	result.seed = from.seed + (to.seed-from.seed)*amount
	return result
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

func spaceBackgroundLandmarks() [8][4]float32 {
	// xy = unique normalized viewport anchor, z = deep parallax, w = scale.
	// These are finite positions: sustained travel carries each body fully out
	// of view instead of wrapping it back into the sky.
	return [8][4]float32{
		{0.46, -0.19, 0.000018, 0.78},
		{-0.48, 0.14, 0.000021, 0.70},
		{0.53, 0.20, 0.000024, 0.62},
		{-0.40, -0.24, 0.000020, 0.68},
		{0.34, 0.23, 0.000017, 0.65},
		{-0.38, -0.16, 0.000022, 0.72},
		{0.43, -0.20, 0.000019, 0.74},
		{-0.31, 0.17, 0.000016, 0.82},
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
			style: [4]float32{2.10, 3.60, -0.025, 0.62}, mode: 0, seed: 0.11,
		}
	case "crystal_reach":
		return backgroundPalette{
			a: [3]float32{0.28, 0.15, 0.72}, b: [3]float32{0.05, 0.58, 0.88}, accent: [3]float32{0.77, 0.34, 0.94},
			style: [4]float32{2.85, 5.20, -0.045, 0.74}, mode: 1, seed: 0.37,
		}
	case "ember_expanse":
		return backgroundPalette{
			a: [3]float32{0.78, 0.12, 0.05}, b: [3]float32{0.72, 0.30, 0.04}, accent: [3]float32{1.00, 0.62, 0.16},
			style: [4]float32{1.80, 4.45, 0.045, 1.28}, mode: 2, seed: 0.63,
		}
	case "iron_frontier":
		return backgroundPalette{
			a: [3]float32{0.03, 0.48, 0.23}, b: [3]float32{0.08, 0.24, 0.13}, accent: [3]float32{0.66, 0.88, 0.30},
			style: [4]float32{3.05, 3.25, 0.065, 1.02}, mode: 3, seed: 0.89,
		}
	case "ion_bloom":
		return backgroundPalette{
			a: [3]float32{0.13, 0.11, 0.62}, b: [3]float32{0.04, 0.57, 0.70}, accent: [3]float32{1.00, 0.31, 0.61},
			style: [4]float32{2.38, 5.75, -0.015, 0.86}, mode: 4, seed: 0.24,
		}
	case "ashfall_verge":
		return backgroundPalette{
			a: [3]float32{0.19, 0.16, 0.15}, b: [3]float32{0.36, 0.25, 0.16}, accent: [3]float32{0.93, 0.48, 0.16},
			style: [4]float32{1.55, 6.10, 0.075, 1.45}, mode: 5, seed: 0.48,
		}
	case "verdigris_shoals":
		return backgroundPalette{
			a: [3]float32{0.03, 0.40, 0.36}, b: [3]float32{0.32, 0.17, 0.08}, accent: [3]float32{0.78, 0.56, 0.24},
			style: [4]float32{3.55, 4.30, 0.015, 1.12}, mode: 6, seed: 0.72,
		}
	case "eventide_halo":
		return backgroundPalette{
			a: [3]float32{0.17, 0.08, 0.27}, b: [3]float32{0.12, 0.16, 0.39}, accent: [3]float32{0.93, 0.78, 0.48},
			style: [4]float32{4.15, 2.85, -0.075, 0.52}, mode: 7, seed: 0.96,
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
		mode:   -1,
		seed:   seed,
	}
}

func backgroundPaletteAt(position movement.Point, world session.WorldDefinition, biomes []session.BiomeDefinition) backgroundPalette {
	return backgroundPaletteFor(biomeAt(position, world, biomes))
}

func backgroundPalettePairAt(position movement.Point, boundary float64, world session.WorldDefinition, biomes []session.BiomeDefinition) (from, to backgroundPalette, ok bool) {
	dx, dy := position.X-world.StationX, position.Y-world.StationY
	radius := math.Hypot(dx, dy)
	if radius <= .001 || boundary <= 1 {
		return backgroundPalette{}, backgroundPalette{}, false
	}
	axisX, axisY := dx/radius, dy/radius
	inner := movement.Point{
		X: world.StationX + axisX*(boundary-1),
		Y: world.StationY + axisY*(boundary-1),
	}
	outer := movement.Point{
		X: world.StationX + axisX*(boundary+1),
		Y: world.StationY + axisY*(boundary+1),
	}
	innerBiome := biomeAt(inner, world, biomes)
	outerBiome := biomeAt(outer, world, biomes)
	if innerBiome.ID == "" || outerBiome.ID == "" || innerBiome.ID == outerBiome.ID {
		return backgroundPalette{}, backgroundPalette{}, false
	}
	return backgroundPaletteFor(innerBiome), backgroundPaletteFor(outerBiome), true
}

func backgroundTransitionAt(position, velocity movement.Point, world session.WorldDefinition, biomes []session.BiomeDefinition) backgroundTransition {
	result := backgroundTransition{
		palette:          backgroundPaletteAt(position, world, biomes),
		environmentAlpha: 1,
		flow:             1,
	}
	dx, dy := position.X-world.StationX, position.Y-world.StationY
	radius := math.Hypot(dx, dy)
	nearest := math.MaxFloat64
	nearestBoundary := 0.0
	for _, biome := range biomes {
		for _, boundary := range [...]float64{biome.MinDistance, biome.MaxDistance} {
			if boundary <= 0 || boundary >= 999999999 {
				continue
			}
			distance := math.Abs(radius - boundary)
			if distance < nearest {
				nearest = distance
				nearestBoundary = boundary
			}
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
		if from, to, ok := backgroundPalettePairAt(position, nearestBoundary, world, biomes); ok {
			blend := (radius - (nearestBoundary - backgroundTransitionGU)) / (backgroundTransitionGU * 2)
			result.palette = mixBackgroundPalettes(from, to, smoothUnit(float32(blend)))
		}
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
	mode := int(transition.palette.mode)
	if mode < 0 || mode >= len(landmarks) {
		mode = 0
	}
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
		"BiomeMode":          transition.palette.mode,
		"EnvironmentAlpha":   transition.environmentAlpha,
		"FTLIntensity":       transition.ftlIntensity,
		"TravelDirection":    transition.travelDirection[:],
		"FTLFlow":            transition.flow,
		"BiomeLandmark":      landmarks[mode][:],
	}
	screen.DrawRectShader(w, h, shader, op)
}

func (g *game) drawWorldVignette(screen *ebiten.Image) {
	shader := g.assets.shader(WorldVignetteShaderPath)
	if shader == nil {
		return
	}
	w, h := screen.Bounds().Dx(), screen.Bounds().Dy()
	elapsed := float32(g.effectTime)
	reducedEffects := float32(0)
	if g.settings.ReducedEffects {
		elapsed = 0
		reducedEffects = 1
	}
	radiationDamage, radiationSeverity := float32(0), float32(0)
	if g.mining != nil {
		radiationDamage, radiationSeverity = radiationVignetteState(g.mining.RadiationExposure, g.shipRadiationResistance(), g.mining.Hull, g.mining.MaxHull)
	}
	op := &ebiten.DrawRectShaderOptions{Uniforms: map[string]any{
		"Resolution":        []float32{float32(w), float32(h)},
		"Time":              elapsed,
		"RadiationDamage":   radiationDamage,
		"RadiationSeverity": radiationSeverity,
		"ReducedEffects":    reducedEffects,
	}}
	screen.DrawRectShader(w, h, shader, op)
}

func radiationVignetteState(exposure, resistance, hull, maximum float64) (damage, severity float32) {
	if exposure <= resistance {
		return 0, 0
	}
	severity = .25 + min(float32(.5), float32(max(0, exposure-resistance)/4))
	if maximum > 0 {
		severity = max(severity, float32(1-hull/maximum))
	}
	return 1, min(1, severity)
}

// drawForegroundSpaceVeil is a separate transparent pass intended to run
// after world objects but before target/map annotations and the HUD.
func (g *game) drawForegroundSpaceVeil(screen *ebiten.Image, camera movement.Point, transition backgroundTransition) {
	if !g.settings.SpaceBackground {
		return
	}
	shader := g.assets.shader(SpaceForegroundShaderPath)
	if shader == nil {
		return
	}
	elapsed := float32(g.effectTime)
	if g.settings.ReducedEffects {
		elapsed = 0
	}
	w, h := screen.Bounds().Dx(), screen.Bounds().Dy()
	op := &ebiten.DrawRectShaderOptions{Uniforms: map[string]any{
		"Resolution":         []float32{float32(w), float32(h)},
		"Camera":             []float32{float32(camera.X), float32(camera.Y)},
		"Time":               elapsed,
		"Seed":               transition.palette.seed,
		"ForegroundParallax": spaceForegroundParallax(),
		"NebulaColorA":       transition.palette.a[:],
		"NebulaColorB":       transition.palette.b[:],
		"AccentColor":        transition.palette.accent[:],
		"EnvironmentAlpha":   transition.environmentAlpha,
	}}
	screen.DrawRectShader(w, h, shader, op)
}

func backgroundQualityLabel(value string) string {
	return strings.ToUpper(value)
}
