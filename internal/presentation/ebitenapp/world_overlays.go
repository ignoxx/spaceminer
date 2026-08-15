package ebitenapp

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

func (g *game) drawBiomeIntro(screen *ebiten.Image, p uiPalette, now time.Time) {
	alpha := g.biomeIntro.alpha(now)
	if alpha <= 0 {
		return
	}
	biome, ok := biomeByID(g.biomeIntro.ID, g.content.biomes)
	if !ok {
		return
	}
	families := make([]string, 0, len(biome.AsteroidFamilies))
	for _, weighted := range biome.AsteroidFamilies {
		name := g.content.asteroidFamilies[weighted.FamilyID]
		if name == "" {
			name = strings.ReplaceAll(weighted.FamilyID, "_", " ")
		}
		families = append(families, strings.ToUpper(name))
	}
	ink := color.RGBA{R: p.text.R, G: p.text.G, B: p.text.B, A: uint8(235 * alpha)}
	accent := color.RGBA{R: p.cyan.R, G: p.cyan.G, B: p.cyan.B, A: uint8(210 * alpha)}
	dim := color.RGBA{R: p.muted.R, G: p.muted.G, B: p.muted.B, A: uint8(205 * alpha)}
	cx := float64(g.width) / 2
	y := float64(g.height) * .22
	drawTextCentered(screen, strings.ToUpper(biome.Name), cx, y, 2.2*g.settings.TextScale, ink)
	vector.StrokeLine(screen, float32(cx)-220, float32(y)+52, float32(cx)+220, float32(y)+52, 1.5, accent, true)
	drawTextCentered(screen, strings.Join(families, "  /  "), cx, y+76, .92*g.settings.TextScale, accent)
	drawTextCentered(screen, fmt.Sprintf("Radiation %.0f · %s", biome.Radiation, strings.ToUpper(biome.ExplorationSignificance)), cx, y+104, .74*g.settings.TextScale, dim)
}
