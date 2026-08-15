package ebitenapp

import (
	"fmt"
	"image/color"
	"sort"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

type hudReadout struct {
	hull, maxHull, energy, maxEnergy float64
	cargo, maxCargo                  uint32
	radiation                        float64
}

func (g *game) flightHUDReadout() hudReadout {
	value := hudReadout{}
	if g.mining != nil {
		value.hull, value.maxHull = g.mining.Hull, g.mining.MaxHull
		value.energy, value.maxEnergy = g.mining.Energy, g.mining.MaxEnergy
		value.radiation = g.mining.RadiationExposure
	}
	if g.cargo != nil {
		value.cargo, value.maxCargo = g.cargo.Used, g.cargo.Capacity
	}
	return value
}

func hudFraction(value, maximum float64) float32 {
	if maximum <= 0 {
		return 0
	}
	return float32(max(0, min(1, value/maximum)))
}

func lootFeedbackText(update *spaceminerpb.LootUpdate) string {
	if update == nil || len(update.Extracted) == 0 {
		return ""
	}
	items := append([]*spaceminerpb.CargoItem(nil), update.Extracted...)
	sort.Slice(items, func(i, j int) bool { return items[i].ResourceId < items[j].ResourceId })
	parts := make([]string, 0, len(items))
	for _, item := range items {
		if item != nil {
			parts = append(parts, fmt.Sprintf("+%d %s", item.Quantity, strings.ToUpper(item.ResourceId)))
		}
	}
	return "LOOT  " + strings.Join(parts, "  ·  ")
}

func (g *game) shipRadiationResistance() float64 {
	ship, _ := g.ship(g.currentShipID)
	return ship.RadiationResistance
}

func drawTextRight(screen *ebiten.Image, value string, right, y, scale float64, clr color.RGBA) {
	width, _ := measureText(value, scale)
	drawText(screen, value, right-width, y, scale, clr)
}

func measureText(value string, scale float64) (float64, float64) {
	sprite := activeTextSprites.get(value, activeFontRuntime, scale)
	return float64(sprite.Bounds().Dx()) / textSupersample, float64(sprite.Bounds().Dy()) / textSupersample
}
