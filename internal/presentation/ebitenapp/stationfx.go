package ebitenapp

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/ignoxx/spaceminer/internal/presentation"
)

const StationShaderPath = "shaders/station.kage"

const stationDisplayFrame = 0

func stationFrameAt(float64) int {
	// Keep the station on one authored three-quarter view until its eventual
	// animation has a gameplay reason rather than reading as ship steering.
	return stationDisplayFrame
}

func stationFloatOffset(effectTime float64, reducedEffects bool) (float32, float32) {
	if reducedEffects {
		return 0, 0
	}
	// This is intentionally screen-space presentation motion. The station's
	// authoritative world position and docking radius never move.
	return float32(math.Sin(effectTime*.39) * 1.35), float32(math.Cos(effectTime*.31) * .8)
}

func (g *game) drawStationSprite(screen *ebiten.Image, at presentation.Point, size float32, label, logicalAsset string, p uiPalette) bool {
	baseSprite := g.assets.rotatingSprite(logicalAsset)
	normalSprite := g.assets.rotatingSprite(normalMapPath(logicalAsset))
	shader := g.assets.shader(StationShaderPath)
	if baseSprite == nil || normalSprite == nil || shader == nil {
		return false
	}
	frameIndex := stationFrameAt(g.effectTime)
	base := baseSprite.Frame(frameIndex)
	normal := normalSprite.Frame(frameIndex)
	bounds := base.Bounds()
	if bounds.Size() != normal.Bounds().Size() {
		return false
	}
	if g.stationSpriteSurface == nil || g.stationSpriteSurface.Bounds().Size() != bounds.Size() {
		g.stationSpriteSurface = ebiten.NewImage(bounds.Dx(), bounds.Dy())
		g.stationGlowSurface = ebiten.NewImage(bounds.Dx(), bounds.Dy())
	}
	processed := g.stationSpriteSurface
	processed.Clear()
	options := &ebiten.DrawRectShaderOptions{Uniforms: map[string]any{
		"Time":       float32(g.effectTime),
		"LightAngle": float32(-.68),
		"GlowOnly":   float32(0),
	}}
	options.Images[0] = base
	options.Images[1] = normal
	processed.DrawRectShader(bounds.Dx(), bounds.Dy(), shader, options)

	scale := float64(size) / float64(max(bounds.Dx(), bounds.Dy()))
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Translate(-float64(bounds.Dx())/2, -float64(bounds.Dy())/2)
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(float64(at.X), float64(at.Y))

	floatX, floatY := stationFloatOffset(g.effectTime, g.settings.ReducedEffects)
	at.X += floatX
	at.Y += floatY
	op.GeoM.Translate(float64(floatX), float64(floatY))

	if !g.settings.ReducedEffects {
		glow := g.stationGlowSurface
		glow.Clear()
		glowOptions := &ebiten.DrawRectShaderOptions{Uniforms: map[string]any{
			"Time":       float32(g.effectTime),
			"LightAngle": float32(-.68),
			"GlowOnly":   float32(1),
		}}
		glowOptions.Images[0] = base
		glowOptions.Images[1] = normal
		glow.DrawRectShader(bounds.Dx(), bounds.Dy(), shader, glowOptions)
		drawStationLightBloom(screen, glow, op)
	}
	screen.DrawImage(processed, op)
	drawGalleryWorldLabel(screen, label, at.X, at.Y+size*.5+18, max(200, size*1.35), galleryLabel, 1, galleryTheme.Text)
	return true
}

func drawStationLightBloom(screen, glow *ebiten.Image, base *ebiten.DrawImageOptions) {
	passes := []struct {
		x, y  float64
		alpha float32
	}{
		{-6, 0, .10}, {6, 0, .10}, {0, -6, .10}, {0, 6, .10},
		{-3, -3, .15}, {3, -3, .15}, {-3, 3, .15}, {3, 3, .15},
		{0, 0, .34},
	}
	for _, pass := range passes {
		op := *base
		op.Blend = ebiten.BlendLighter
		op.ColorScale.ScaleAlpha(pass.alpha)
		op.GeoM.Translate(pass.x, pass.y)
		screen.DrawImage(glow, &op)
	}
}
