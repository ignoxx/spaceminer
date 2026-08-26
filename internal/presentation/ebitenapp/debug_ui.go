package ebitenapp

import (
	"fmt"
	"image"
	"strings"

	"github.com/ebitengine/debugui"

	"github.com/ignoxx/spaceminer/internal/assets"
)

// updateShowcaseDebugUI is the artist-facing control surface for the offline
// lab. It edits only deterministic fixture state; the actual rendering and FX
// paths remain the same ones used by connected play.
func (g *game) updateShowcaseDebugUI() (debugui.InputCapturingState, error) {
	fixture := g.showcase
	if fixture == nil {
		return 0, nil
	}
	return g.debugUI.Update(func(ctx *debugui.Context) error {
		ctx.SetScale(1)
		left := max(12, g.width-420)
		ctx.Window("SPACEMINER / PRESENTATION LAB", image.Rect(left, 16, g.width-16, g.height-16), func(_ debugui.ContainerLayout) {
			ctx.Text("AUTHORED OBJECTS · LIVE EFFECTS · NO SERVER")

			shipNames := make([]string, len(fixture.Ships))
			for i, ship := range fixture.Ships {
				shipNames[i] = ship.Label
			}
			ctx.Header("SHIP", true, func() {
				if len(shipNames) > 0 {
					fixture.SelectedShip = min(max(0, fixture.SelectedShip), len(shipNames)-1)
					ctx.Dropdown(&fixture.SelectedShip, shipNames).On(func() {
						g.showcaseVariation = 0
						fixture.Cue = assets.CueShipSelection
					})
					shipObject := selectedShowcaseShip(fixture)
					ctx.Text(fmt.Sprintf("%s  ·  %.0f logical px", shipObject.ID, shipObject.Size))
					if ship, ok := g.ship(shipObject.ID); ok && len(ship.VisualVariations) > 0 {
						variationNames := make([]string, len(ship.VisualVariations))
						for i, variation := range ship.VisualVariations {
							variationNames[i] = variation.Name
						}
						g.showcaseVariation = min(max(0, g.showcaseVariation), len(variationNames)-1)
						ctx.Text("VISUAL VARIATION")
						ctx.Dropdown(&g.showcaseVariation, variationNames)
					}
				}
				ctx.Checkbox(&fixture.HeroFlying, "Engine / flight state")
				ctx.Text("ROTATION")
				ctx.SliderF(&g.showcaseShipAngle, -3.14, 3.14, .05, 2)
			})

			asteroidNames := make([]string, len(fixture.Asteroids))
			for i, asteroid := range fixture.Asteroids {
				asteroidNames[i] = asteroid.Label
			}
			ctx.Header("ASTEROID + MINING", true, func() {
				if len(asteroidNames) > 0 {
					fixture.SelectedAsteroid = min(max(0, fixture.SelectedAsteroid), len(asteroidNames)-1)
					ctx.Dropdown(&fixture.SelectedAsteroid, asteroidNames)
					asteroid := fixture.Asteroids[fixture.SelectedAsteroid]
					ctx.Text(fmt.Sprintf("HP %.1f / %.1f  ·  %s", asteroid.HP, asteroid.MaxHP, strings.ToUpper(asteroid.Kind)))
				}
				ctx.Checkbox(&fixture.Mining, "Mining active")
				ctx.Checkbox(&fixture.Asteroids[fixture.SelectedAsteroid].Orbital, "Orbital motion")
				hp := float64(fixture.Asteroids[fixture.SelectedAsteroid].HP)
				maxHP := max(1, float64(fixture.Asteroids[fixture.SelectedAsteroid].MaxHP))
				ctx.Text("REMAINING HP")
				ctx.SliderF(&hp, 0, maxHP, .5, 1).On(func() {
					fixture.Asteroids[fixture.SelectedAsteroid].HP = float32(hp)
				})
				size := int(fixture.Asteroids[fixture.SelectedAsteroid].Size)
				ctx.Text("DISPLAY SIZE")
				ctx.Slider(&size, 80, 280, 4).On(func() {
					fixture.Asteroids[fixture.SelectedAsteroid].Size = float32(size)
				})
				ctx.Text("MINING SPEED / DRILL / WEAR RATE")
				ctx.SliderF(&g.showcaseMiningSpeed, 1, 12, .5, 1)
				ctx.SliderF(&g.showcaseDrillPower, 1, 40, 1, 0)
				ctx.SliderF(&g.showcaseWearRate, .1, 6, .1, 1)
				ctx.Button("RESTORE ASTEROID").On(func() {
					selected := &fixture.Asteroids[fixture.SelectedAsteroid]
					selected.HP = selected.MaxHP
				})
				ctx.Button("TRIGGER DEPLETION").On(func() {
					fixture.Asteroids[fixture.SelectedAsteroid].HP = .01
				})
			})

			familyIDs := showcaseFamilyIDs(g.content)
			familyNames := make([]string, len(familyIDs))
			for i, id := range familyIDs {
				familyNames[i] = g.content.asteroidFamilies[id]
				if familyNames[i] == "" {
					familyNames[i] = id
				}
			}
			ctx.Header("AUTHORED ASTEROID FAMILY", true, func() {
				g.showcaseFamilyIndex = min(max(0, g.showcaseFamilyIndex), len(familyNames)-1)
				ctx.Dropdown(&g.showcaseFamilyIndex, familyNames)
				familyID := familyIDs[g.showcaseFamilyIndex]
				ctx.Text(fmt.Sprintf("%s  ·  %s", familyID, g.content.asteroidVisuals[familyID]))
			})

			biomes := showcaseBackgroundBiomes()
			biomeNames := make([]string, len(biomes))
			for i, biome := range biomes {
				biomeNames[i] = biome.Name
			}
			ctx.Header("ENVIRONMENT", true, func() {
				g.showcaseBiomeIndex = min(max(0, g.showcaseBiomeIndex), len(biomeNames)-1)
				ctx.Dropdown(&g.showcaseBiomeIndex, biomeNames)
				ctx.Checkbox(&g.showcaseStation, "Central station turntable")
				ctx.Checkbox(&g.showcaseTransition, "FTL transition")
				ctx.Checkbox(&g.settings.SpaceBackground, "Space background")
				ctx.Checkbox(&fixture.Bloom, "Bloom")
				ctx.Checkbox(&g.settings.ReducedEffects, "Reduced effects")
			})

			ctx.Header("HUD + AUDIO", false, func() {
				uiIndex := 0
				for i, value := range showcaseUIStates {
					if value == fixture.UIState {
						uiIndex = i
						break
					}
				}
				ctx.Dropdown(&uiIndex, showcaseUIStates).On(func() { fixture.UIState = showcaseUIStates[uiIndex] })
				cues := assets.Cues()
				cueNames := make([]string, len(cues))
				cueIndex := 0
				for i, cue := range cues {
					cueNames[i] = string(cue)
					if cue == fixture.Cue {
						cueIndex = i
					}
				}
				ctx.Dropdown(&cueIndex, cueNames).On(func() { fixture.Cue = cues[cueIndex] })
				ctx.Button("PLAY CUE").On(func() { g.triggerCue(fixture.Cue) })
			})

			ctx.Text(g.assets.status())
		})
		return nil
	})
}
