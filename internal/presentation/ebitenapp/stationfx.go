package ebitenapp

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/ignoxx/spaceminer/internal/presentation"
)

const StationShaderPath = "shaders/station.kage"

const stationRotationPeriod = 96.0

func stationFrameAt(effectTime float64) int {
	phase := math.Mod(effectTime, stationRotationPeriod)
	if phase < 0 {
		phase += stationRotationPeriod
	}
	return int(phase / stationRotationPeriod * spriteSheetFrames)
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
	}
	processed := g.stationSpriteSurface
	processed.Clear()
	options := &ebiten.DrawRectShaderOptions{Uniforms: map[string]any{
		"Time":       float32(g.effectTime),
		"LightAngle": float32(-.68),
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

	// A restrained local aura separates the hub from the safe-zone ring while
	// keeping the tall silhouette dominant.
	aura := color.RGBA{R: p.cyan.R, G: p.cyan.G, B: p.cyan.B, A: 28}
	drawGlow(screen, at.X, at.Y, size*.86, float32(aura.R)/255, float32(aura.G)/255, float32(aura.B)/255, float32(aura.A)/255)
	screen.DrawImage(processed, op)
	drawTextCentered(screen, label, float64(at.X), float64(at.Y+size*.42+18), .92, p.text)
	return true
}
