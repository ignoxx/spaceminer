package ebitenapp

import (
	"github.com/hajimehoshi/ebiten/v2"
)

func deathNoticeOpenHangarRect(r rectangle) rectangle {
	u := min(r.width/760, r.height/430)
	return rectangle{x: r.x + r.width - 298*u, y: r.y + r.height - 74*u, width: 270 * u, height: 48 * u}
}

func (g *game) drawDeathNotice(screen *ebiten.Image, r rectangle, p uiPalette) {
	g.drawConnectedGalleryDeath(screen, p)
}

func (g *game) handleDeathNoticeClick(x, y float32, layout interfaceLayout) error {
	_ = layout
	if deathNoticeOpenHangarRect(g.connectedGalleryDeathPanel()).contains(x, y) {
		g.dismissDeathNotice()
	}
	return nil
}

func (g *game) dismissDeathNotice() {
	g.deathNoticeOpen = false
	g.openStationWorkspace()
	g.stationTab = 0
}
