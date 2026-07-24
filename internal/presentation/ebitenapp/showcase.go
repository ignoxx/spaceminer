package ebitenapp

import (
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/ignoxx/spaceminer/internal/assets"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/presentation"
	"github.com/ignoxx/spaceminer/internal/session"
)

var showcaseUIStates = []string{"EXPEDITION HUD", "CARGO FULL", "DISCOVERY", "ACHIEVEMENT"}

type showcaseHUDState struct {
	Hull, MaxHull        float32
	Energy, MaxEnergy    float32
	Cargo, CargoCapacity float32
	NoticeKind           notificationKind
	Notice               string
}

func showcaseHUDFor(name string) showcaseHUDState {
	state := showcaseHUDState{Hull: 82, MaxHull: 100, Energy: 61, MaxEnergy: 100, Cargo: 18, CargoCapacity: 24}
	switch name {
	case "CARGO FULL":
		state.Cargo = state.CargoCapacity
		state.NoticeKind, state.Notice = notificationCargo, "Cargo hold full · return to station"
	case "DISCOVERY":
		state.NoticeKind, state.Notice = notificationDiscovery, "New discovery · Ferrite"
	case "ACHIEVEMENT":
		state.NoticeKind, state.Notice = notificationAchievement, "Achievement unlocked · First Haul"
	}
	return state
}

func (g *game) updateShowcase() error {
	fixture := g.showcase
	if fixture == nil {
		return nil
	}
	if inpututil.IsKeyJustPressed(ebiten.Key1) {
		fixture.SelectedShip = (fixture.SelectedShip + 1) % len(fixture.Ships)
		fixture.Cue = assets.CueShipSelection
	}
	if inpututil.IsKeyJustPressed(ebiten.Key2) {
		fixture.SelectedAsteroid = (fixture.SelectedAsteroid + 1) % len(fixture.Asteroids)
	}
	if inpututil.IsKeyJustPressed(ebiten.Key3) {
		fixture.Mining = !fixture.Mining
	}
	if inpututil.IsKeyJustPressed(ebiten.Key4) {
		switch fixture.CrowdSize {
		case 0:
			fixture.CrowdSize = 8
		case 8:
			fixture.CrowdSize = 32
		default:
			fixture.CrowdSize = 0
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.Key5) {
		for i, state := range showcaseUIStates {
			if state == fixture.UIState {
				fixture.UIState = showcaseUIStates[(i+1)%len(showcaseUIStates)]
				break
			}
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.Key6) {
		cues := assets.Cues()
		for i, cue := range cues {
			if cue == fixture.Cue {
				fixture.Cue = cues[(i+1)%len(cues)]
				break
			}
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyB) {
		fixture.Bloom = !fixture.Bloom
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyG) {
		g.settings.SpaceBackground = !g.settings.SpaceBackground
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyQ) {
		g.settings.BackgroundQuality = nextBackgroundQuality(g.settings.BackgroundQuality)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyN) {
		g.showcaseBiomeIndex = (g.showcaseBiomeIndex + 1) % len(showcaseBackgroundBiomes())
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyT) {
		g.showcaseTransition = !g.showcaseTransition
	}
	if inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		g.triggerCue(fixture.Cue)
	}
	return nil
}

func advanceEffectTime(current, elapsedSeconds float64) float64 {
	if elapsedSeconds <= 0 {
		return current
	}
	return current + elapsedSeconds
}

func (g *game) drawShowcase(screen *ebiten.Image, p uiPalette) {
	fixture := g.showcase
	if fixture == nil {
		return
	}
	g.ensureShowcaseSurfaces()
	g.worldSurface.Clear()
	biomes := showcaseBackgroundBiomes()
	biome := biomes[g.showcaseBiomeIndex%len(biomes)]
	backgroundCamera := movement.Point{
		X: math.Sin(g.effectTime*.11) * 18000,
		Y: math.Cos(g.effectTime*.08) * 12000,
	}
	palette := backgroundPaletteFor(biome)
	if g.showcaseTransition {
		backgroundCamera = movement.Point{X: 6000 + math.Sin(g.effectTime*.35)*1100}
		palette = backgroundPaletteAt(backgroundCamera, session.WorldDefinition{}, biomes)
		biome.Name = "Safe Belt ↔ Crystal Reach"
	}
	g.drawSpaceBackground(g.worldSurface, backgroundCamera, palette)
	g.worldSurface.DrawImage(g.starsSurface, nil)

	ship := fixture.Ships[fixture.SelectedShip]
	asteroid := fixture.Asteroids[fixture.SelectedAsteroid]
	asteroid.At = fixturePosition(asteroid, g.effectTime)

	trailEnd := presentation.Point{X: ship.At.X - 130 - 18*float32(math.Sin(g.effectTime*2)), Y: ship.At.Y + 22}
	vector.StrokeLine(g.worldSurface, ship.At.X, ship.At.Y, trailEnd.X, trailEnd.Y, 10, color.RGBA{R: 72, G: 224, B: 226, A: 72}, true)
	if visibleInViewport(ship.At, ship.Size, g.width, g.height) {
		g.drawPresentationObject(g.worldSurface, ship.At, ship.Size, ship.Label, ship.Asset, p.cyan, p)
	}
	if visibleInViewport(asteroid.At, asteroid.Size, g.width, g.height) {
		g.drawPresentationObject(g.worldSurface, asteroid.At, asteroid.Size, asteroid.Label, asteroid.Asset, p.amber, p)
		drawCracks(g.worldSurface, asteroid, p.amber)
	}
	if fixture.Mining {
		drawMiningBeam(g.worldSurface, presentation.Point{X: ship.At.X + ship.Size*.45, Y: ship.At.Y}, presentation.Point{X: asteroid.At.X - asteroid.Size*.45, Y: asteroid.At.Y}, g.effectTime, p.cyan)
	}
	for i := 0; i < fixture.CrowdSize; i++ {
		angle := float64(i) * 2 * math.Pi / float64(max(1, fixture.CrowdSize))
		at := presentation.Point{X: 1270 + float32(math.Cos(angle))*float32(260+i%3*55), Y: 800 + float32(math.Sin(angle))*float32(185+i%4*24)}
		if visibleInViewport(at, 40, g.width, g.height) {
			g.drawPresentationObject(g.worldSurface, at, 40, "PLAYER", ship.Asset, p.text, p)
		}
	}

	if shader := g.assets.shader(fixture.Shader); shader != nil {
		op := &ebiten.DrawRectShaderOptions{}
		op.Images[0] = g.worldSurface
		op.Uniforms = map[string]any{"Time": float32(g.effectTime)}
		screen.DrawRectShader(g.width, g.height, shader, op)
	} else {
		screen.DrawImage(g.worldSurface, nil)
	}
	if fixture.Bloom {
		op := &ebiten.DrawImageOptions{Blend: ebiten.BlendLighter}
		op.ColorScale.ScaleAlpha(.14)
		op.GeoM.Translate(2, 1)
		screen.DrawImage(g.worldSurface, op)
	}
	g.drawShowcaseLab(screen, p, ship, asteroid, biome)
}

func showcaseBackgroundBiomes() []session.BiomeDefinition {
	return []session.BiomeDefinition{
		{ID: "safe_belt", Name: "Safe Belt", MinDistance: 0, MaxDistance: 6000, ArcDegrees: 360},
		{ID: "crystal_reach", Name: "Crystal Reach", MinDistance: 6000, MaxDistance: 1e9, DirectionDegrees: 0, ArcDegrees: 120},
		{ID: "ember_expanse", Name: "Ember Expanse", MinDistance: 6000, MaxDistance: 1e9, DirectionDegrees: 120, ArcDegrees: 120},
		{ID: "iron_frontier", Name: "Iron Frontier", MinDistance: 6000, MaxDistance: 1e9, DirectionDegrees: 240, ArcDegrees: 120},
	}
}

func (g *game) ensureShowcaseSurfaces() {
	if g.worldSurface == nil || g.worldSurface.Bounds().Dx() != g.width || g.worldSurface.Bounds().Dy() != g.height {
		g.worldSurface = ebiten.NewImage(g.width, g.height)
	}
	if g.starsSurface == nil || g.starsSurface.Bounds().Dx() != g.width || g.starsSurface.Bounds().Dy() != g.height {
		g.starsSurface = ebiten.NewImage(g.width, g.height)
		for i, star := range g.scene.Stars {
			if visibleInViewport(star, 4, g.width, g.height) {
				vector.FillCircle(g.starsSurface, star.X, star.Y, float32(1+i%3), color.RGBA{R: 148, G: 190, B: 214, A: 180}, true)
			}
		}
	}
}

func (g *game) drawPresentationObject(screen *ebiten.Image, at presentation.Point, size float32, label, logicalAsset string, accent color.RGBA, p uiPalette) {
	image := g.assets.image(logicalAsset)
	if image == nil {
		drawMissingEntity(screen, at, size, label, accent, p.panel, p.text)
		return
	}
	bounds := image.Bounds()
	scale := float64(size) / float64(max(bounds.Dx(), bounds.Dy()))
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Translate(-float64(bounds.Dx())/2, -float64(bounds.Dy())/2)
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(float64(at.X), float64(at.Y))
	screen.DrawImage(image, op)
	drawText(screen, label, float64(at.X-size/2), float64(at.Y+size/2+20), 1.1, p.text)
}

// drawPresentationIcon renders an object without the world-space label. Modal
// layouts own their labels and must not inherit the placeholder's fixed label
// baseline, which previously caused profile and hangar text collisions.
func (g *game) drawPresentationIcon(screen *ebiten.Image, at presentation.Point, size float32, logicalAsset string, accent color.RGBA, p uiPalette) {
	image := g.assets.image(logicalAsset)
	if image == nil {
		half := size / 2
		x, y := at.X-half, at.Y-half
		vector.FillRect(screen, x, y, size, size, p.panel, false)
		vector.StrokeRect(screen, x, y, size, size, max(2, size*.04), accent, true)
		inset := max(float32(8), size*.16)
		vector.StrokeLine(screen, x+inset, y+inset, x+size-inset, y+size-inset, max(2, size*.04), accent, true)
		vector.StrokeLine(screen, x+size-inset, y+inset, x+inset, y+size-inset, max(2, size*.04), accent, true)
		return
	}
	bounds := image.Bounds()
	scale := float64(size) / float64(max(bounds.Dx(), bounds.Dy()))
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Translate(-float64(bounds.Dx())/2, -float64(bounds.Dy())/2)
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(float64(at.X), float64(at.Y))
	screen.DrawImage(image, op)
}

func (g *game) drawShowcaseLab(screen *ebiten.Image, p uiPalette, ship, asteroid presentation.FixtureObject, biome session.BiomeDefinition) {
	panel := rectangle{x: 54, y: 46, width: 760, height: 390}
	fillPanel(screen, panel, p.panel, p.cyanSoft)
	drawText(screen, "PRESENTATION LAB", 84, 72, 2.0, p.text)
	drawText(screen, "OFFLINE · DETERMINISTIC · NO SERVER STATE", 84, 116, 1.0, p.cyan)
	lines := []string{
		"[1] SHIP  " + ship.Label,
		"[2] ASTEROID  " + asteroid.Label,
		fmt.Sprintf("[3] MINING  %t    [4] CROWD  %d", g.showcase.Mining, g.showcase.CrowdSize),
		"[5] UI  " + g.showcase.UIState,
		"[6] AUDIO  " + string(g.showcase.Cue) + "    [SPACE] PLAY",
		fmt.Sprintf("[B] BLOOM  %t    KAGE + AA + OFFSCREEN", g.showcase.Bloom),
		fmt.Sprintf("[G] SPACE BACKGROUND  %t    [Q] QUALITY  %s", g.settings.SpaceBackground, backgroundQualityLabel(g.settings.BackgroundQuality)),
		fmt.Sprintf("[N] BIOME  %s    [T] TRANSITION  %t", biome.Name, g.showcaseTransition),
		g.assets.status(),
	}
	for i, line := range lines {
		clr := p.text
		if i == len(lines)-1 {
			clr = p.amber
		}
		drawText(screen, line, 84, float64(158+i*28), .98, clr)
	}
	state := showcaseHUDFor(g.showcase.UIState)
	status := rectangle{x: 1870, y: 60, width: 620, height: 320}
	fillPanel(screen, status, p.panel, p.cyanSoft)
	drawText(screen, g.showcase.UIState, float64(status.x+26), float64(status.y+24), 1.35, p.text)
	drawText(screen, fmt.Sprintf("HULL  %.0f / %.0f", state.Hull, state.MaxHull), float64(status.x+26), float64(status.y+72), 1.0, p.text)
	drawBar(screen, status.x+220, status.y+76, 360, 14, state.Hull/state.MaxHull, p.amber, p.cyanSoft)
	drawText(screen, fmt.Sprintf("ENERGY  %.0f / %.0f", state.Energy, state.MaxEnergy), float64(status.x+26), float64(status.y+112), 1.0, p.text)
	drawBar(screen, status.x+220, status.y+116, 360, 14, state.Energy/state.MaxEnergy, p.cyan, p.cyanSoft)
	drawText(screen, fmt.Sprintf("CARGO  %.0f / %.0f", state.Cargo, state.CargoCapacity), float64(status.x+26), float64(status.y+152), 1.0, p.text)
	cargoColor := p.text
	if state.Cargo == state.CargoCapacity {
		cargoColor = p.amber
	}
	drawBar(screen, status.x+220, status.y+156, 360, 14, state.Cargo/state.CargoCapacity, cargoColor, p.cyanSoft)
	if state.Notice != "" {
		drawNotificationCard(screen, rectangle{x: status.x + 24, y: status.y + 196, width: status.width - 48, height: 62}, state.NoticeKind, state.Notice, p, 1)
	}
	drawText(screen, "FIXTURE VALUES · SHOWCASE ONLY", float64(status.x+26), float64(status.y+280), .9, p.muted)
}

func fixturePosition(object presentation.FixtureObject, elapsed float64) presentation.Point {
	if !object.Orbital || object.PeriodSec <= 0 {
		return object.At
	}
	angle := elapsed / object.PeriodSec * 2 * math.Pi
	return presentation.Point{X: object.At.X + float32(math.Cos(angle))*object.OrbitX, Y: object.At.Y + float32(math.Sin(angle))*object.OrbitY}
}

func visibleInViewport(at presentation.Point, size float32, width, height int) bool {
	half := size / 2
	return at.X+half >= 0 && at.X-half <= float32(width) && at.Y+half >= 0 && at.Y-half <= float32(height)
}

func drawCracks(screen *ebiten.Image, asteroid presentation.FixtureObject, clr color.RGBA) {
	if asteroid.MaxHP <= 0 || asteroid.HP >= asteroid.MaxHP {
		return
	}
	length := asteroid.Size * (1 - asteroid.HP/asteroid.MaxHP) * .42
	vector.StrokeLine(screen, asteroid.At.X, asteroid.At.Y-asteroid.Size*.2, asteroid.At.X-length, asteroid.At.Y+length, 3, clr, true)
	vector.StrokeLine(screen, asteroid.At.X-length*.35, asteroid.At.Y+length*.35, asteroid.At.X+length*.3, asteroid.At.Y+length*.72, 2, clr, true)
}
