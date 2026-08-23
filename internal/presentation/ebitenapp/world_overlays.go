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
	ink := color.RGBA{R: galleryTheme.Text.R, G: galleryTheme.Text.G, B: galleryTheme.Text.B, A: uint8(235 * alpha)}
	accent := color.RGBA{R: galleryTheme.Accent.R, G: galleryTheme.Accent.G, B: galleryTheme.Accent.B, A: uint8(210 * alpha)}
	dim := color.RGBA{R: galleryTheme.TextMuted.R, G: galleryTheme.TextMuted.G, B: galleryTheme.TextMuted.B, A: uint8(205 * alpha)}
	y := float32(g.height) * .22
	galleryTextCentered(screen, strings.ToUpper(biome.Name), rectangle{0, y, float32(g.width), 42}, galleryDisplay, g.settings.TextScale, ink)
	vector.StrokeLine(screen, float32(g.width)/2-220, y+52, float32(g.width)/2+220, y+52, 1.5, accent, true)
	galleryTextCentered(screen, strings.Join(families, "  /  "), rectangle{0, y + 68, float32(g.width), 32}, galleryLabel, g.settings.TextScale, accent)
	galleryTextCentered(screen, fmt.Sprintf("Radiation %.0f · %s", biome.Radiation, strings.ToUpper(biome.ExplorationSignificance)), rectangle{0, y + 98, float32(g.width), 28}, galleryCaption, g.settings.TextScale, dim)
}
