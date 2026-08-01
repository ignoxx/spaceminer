package ebitenapp

import (
	"math"

	"github.com/ignoxx/spaceminer/internal/assets"
	"github.com/ignoxx/spaceminer/internal/movement"
)

func (g *game) updateAmbient() {
	if g.assets == nil {
		return
	}
	kind := assets.AmbientDeep
	if g.session == nil {
		if g.showcaseStation {
			kind = assets.AmbientStation
		} else if g.showcaseBiomeIndex == 0 {
			kind = assets.AmbientSafe
		}
		g.assets.updateAmbient(kind, g.settings.MasterVolume*.42)
		return
	}
	if g.station != nil && g.station.Docked {
		kind = assets.AmbientStation
	} else if g.playerInSafeAudioZone() {
		kind = assets.AmbientSafe
	}
	g.assets.updateAmbient(kind, g.settings.MasterVolume*.42)
}

func (g *game) playerInSafeAudioZone() bool {
	flight := g.flights[g.playerShipID]
	if flight == nil {
		return true
	}
	position := flight.State.Position
	station := movement.Point{X: g.content.world.StationX, Y: g.content.world.StationY}
	if math.Hypot(position.X-station.X, position.Y-station.Y) <= g.content.world.SafeZoneRadius {
		return true
	}
	biome, ok := biomeAt(position, g.content.world, g.content.biomes), true
	return ok && biome.Radiation <= 1
}
