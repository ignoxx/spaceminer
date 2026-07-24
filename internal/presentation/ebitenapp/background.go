package ebitenapp

import (
	"hash/fnv"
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
)

type backgroundPalette struct {
	a, b, accent [3]float32
	seed         float32
}

type backgroundDepthRatios struct {
	cloud [2]float32
	stars [4]float32
}

func spaceBackgroundDepthRatios() backgroundDepthRatios {
	// One game unit is one screen pixel at the connected camera's MVP scale.
	// At starter-ship speed these ratios move medium-detail foreground stars
	// about 17 px/s, the closer cloud bank about 7 px/s, and the far cloud bank
	// about 1 px/s.
	return backgroundDepthRatios{
		cloud: [2]float32{0.00004, 0.00038},
		stars: [4]float32{0.025, 0.075, 0.16, 0.26},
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
	palettes := map[string]backgroundPalette{
		"safe_belt":     {a: [3]float32{0.08, 0.31, 0.56}, b: [3]float32{0.05, 0.58, 0.62}, accent: [3]float32{0.35, 0.80, 0.92}, seed: 0.11},
		"crystal_reach": {a: [3]float32{0.28, 0.15, 0.72}, b: [3]float32{0.05, 0.58, 0.88}, accent: [3]float32{0.77, 0.34, 0.94}, seed: 0.37},
		"ember_expanse": {a: [3]float32{0.78, 0.12, 0.05}, b: [3]float32{0.72, 0.30, 0.04}, accent: [3]float32{1.00, 0.62, 0.16}, seed: 0.63},
		"iron_frontier": {a: [3]float32{0.03, 0.48, 0.23}, b: [3]float32{0.08, 0.24, 0.13}, accent: [3]float32{0.66, 0.88, 0.30}, seed: 0.89},
	}
	if palette, ok := palettes[biome.ID]; ok {
		return palette
	}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(biome.ID + "\x00" + biome.Background))
	seed := float32(hash.Sum32()%10000) / 10000
	return backgroundPalette{
		a:      [3]float32{0.12 + seed*.24, 0.12, 0.42},
		b:      [3]float32{0.06, 0.22 + seed*.24, 0.38},
		accent: [3]float32{0.42, 0.48, 0.82},
		seed:   seed,
	}
}

func (g *game) drawSpaceBackground(screen *ebiten.Image, camera movement.Point, biome session.BiomeDefinition) {
	if !g.settings.SpaceBackground {
		return
	}
	shader := g.assets.shader(SpaceBackgroundShaderPath)
	if shader == nil {
		return
	}
	palette := backgroundPaletteFor(biome)
	depth := spaceBackgroundDepthRatios()
	elapsed := float32(g.effectTime)
	if g.settings.ReducedEffects {
		elapsed = 0
	}
	op := &ebiten.DrawRectShaderOptions{}
	op.Uniforms = map[string]any{
		"Resolution":    []float32{float32(g.width), float32(g.height)},
		"Camera":        []float32{float32(camera.X), float32(camera.Y)},
		"Time":          elapsed,
		"Quality":       backgroundQualityLevel(g.settings.BackgroundQuality),
		"Seed":          palette.seed,
		"CloudParallax": depth.cloud[:],
		"StarParallax":  depth.stars[:],
		"NebulaColorA":  palette.a[:],
		"NebulaColorB":  palette.b[:],
		"AccentColor":   palette.accent[:],
	}
	screen.DrawRectShader(g.width, g.height, shader, op)
}

func backgroundQualityLabel(value string) string {
	return strings.ToUpper(value)
}
