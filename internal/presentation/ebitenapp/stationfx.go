package ebitenapp

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/ignoxx/spaceminer/internal/presentation"
)

const StationShaderPath = "shaders/station.kage"

func (g *game) drawStationSprite(screen *ebiten.Image, at presentation.Point, size float32, label, logicalAsset string, p uiPalette) bool {
	base := g.assets.image(logicalAsset)
	normal := g.assets.image(normalMapPath(logicalAsset))
	shader := g.assets.shader(StationShaderPath)
	if base == nil || normal == nil || shader == nil {
		return false
	}
	bounds := base.Bounds()
	if bounds.Size() != normal.Bounds().Size() {
		return false
	}
	if g.stationSpriteSurface == nil || g.stationSpriteSurface.Bounds().Size() != bounds.Size() {
		g.stationSpriteSurface = ebiten.NewImage(bounds.Dx(), bounds.Dy())
	}
	processed := g.stationSpriteSurface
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

	// A restrained local aura separates the hub from the safe-zone ring.
	aura := color.RGBA{R: p.cyan.R, G: p.cyan.G, B: p.cyan.B, A: 28}
	drawGlow(screen, at.X, at.Y, size*1.04, float32(aura.R)/255, float32(aura.G)/255, float32(aura.B)/255, float32(aura.A)/255)
	screen.DrawImage(processed, op)
	drawTextCentered(screen, label, float64(at.X), float64(at.Y+size*.42+18), .92, p.text)
	return true
}
