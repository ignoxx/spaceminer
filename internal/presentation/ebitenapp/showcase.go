package ebitenapp

import (
	"fmt"
	"image/color"
	"math"
	"sort"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/ignoxx/spaceminer/internal/assets"
	"github.com/ignoxx/spaceminer/internal/foundation"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/presentation"
	"github.com/ignoxx/spaceminer/internal/session"
)

var showcaseUIStates = []string{"EXPEDITION HUD", "CARGO FULL", "DISCOVERY", "ACHIEVEMENT"}

var fallbackShowcaseFamilyIDs = []string{"foundation", "crystal", "ember", "iron"}

func showcaseFamilyIDs(content sessionContent) []string {
	ids := make([]string, 0, len(content.asteroidVisuals))
	for id := range content.asteroidVisuals {
		if id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return append([]string(nil), fallbackShowcaseFamilyIDs...)
	}
	sort.Strings(ids)
	return ids
}

func (g *game) showcaseFamilyID() string {
	ids := showcaseFamilyIDs(g.content)
	g.showcaseFamilyIndex = min(max(0, g.showcaseFamilyIndex), len(ids)-1)
	return ids[g.showcaseFamilyIndex]
}

func selectedShowcaseShip(fixture *presentation.ShowcaseFixture) presentation.FixtureObject {
	ship := fixture.Ships[fixture.SelectedShip]
	ship.Size = shipWorldSize(ship.ID)
	return ship
}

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
	capturing, err := g.updateShowcaseDebugUI()
	if err != nil {
		return err
	}
	if capturing != 0 {
		return nil
	}
	if inpututil.IsKeyJustPressed(ebiten.Key1) {
		fixture.SelectedShip = (fixture.SelectedShip + 1) % len(fixture.Ships)
		g.showcaseVariation = 0
		fixture.Cue = assets.CueShipSelection
	}
	if inpututil.IsKeyJustPressed(ebiten.Key2) {
		fixture.SelectedAsteroid = (fixture.SelectedAsteroid + 1) % len(fixture.Asteroids)
	}
	if inpututil.IsKeyJustPressed(ebiten.Key3) {
		fixture.Mining = !fixture.Mining
	}
	if inpututil.IsKeyJustPressed(ebiten.Key7) {
		fixture.HeroFlying = !fixture.HeroFlying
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
	if inpututil.IsKeyJustPressed(ebiten.KeyF) {
		g.showcaseFamilyIndex = (g.showcaseFamilyIndex + 1) % len(showcaseFamilyIDs(g.content))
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
	canvas := g.ensureShowcaseCanvas()
	canvas.Clear()
	g.worldSurface.Clear()
	biomes := showcaseBackgroundBiomes()
	biome := biomes[g.showcaseBiomeIndex%len(biomes)]
	backgroundCamera := movement.Point{
		X: math.Sin(g.effectTime*.11) * 18000,
		Y: math.Cos(g.effectTime*.08) * 12000,
	}
	transition := backgroundTransition{palette: backgroundPaletteFor(biome), environmentAlpha: 1, flow: 1}
	if g.showcaseTransition {
		backgroundCamera = movement.Point{X: 6000 + math.Sin(g.effectTime*.35)*1100}
		velocity := movement.Point{X: math.Cos(g.effectTime * .35)}
		transition = backgroundTransitionAt(backgroundCamera, velocity, session.WorldDefinition{}, biomes)
		biome = biomeAt(backgroundCamera, session.WorldDefinition{}, biomes)
		biome.Name += " · FTL corridor"
	}
	g.drawSpaceBackground(g.worldSurface, backgroundCamera, transition)
	g.worldSurface.DrawImage(g.starsSurface, nil)
	if g.showcaseStation && g.content.world.StationVisual != "" {
		stationAt := presentation.Point{X: 520, Y: 515}
		if !g.drawStationSprite(g.worldSurface, stationAt, 920, g.content.world.StationName, g.content.world.StationVisual, p) {
			g.drawPresentationObject(g.worldSurface, stationAt, 920, g.content.world.StationName, g.content.world.StationVisual, p.cyan, p)
		}
	}

	ship := selectedShowcaseShip(fixture)
	asteroid := fixture.Asteroids[fixture.SelectedAsteroid]
	asteroid.At = fixturePosition(asteroid, g.effectTime)

	fxTime := g.effectTime
	if g.settings.ReducedEffects {
		fxTime = 0
	}
	identity := func(x, y float32) (float32, float32) { return x, y }

	heroAt := ship.At
	heroThrottle := float32(1.0)
	shipFrame := angleToFrame(g.showcaseShipAngle)
	if fx := g.shipFXs[showcaseHeroFXID]; fx != nil {
		ex, ey := engineEmitter(ship.ID, shipFrame, ship.Size)
		fx.drawTrail(g.worldSurface, identity, ship.At.X+ex, ship.At.Y+ey, shipFrame, ship.Size, float32(fx.throttle), fxTime)
		heroAt.Y += fx.bobOffset(ship.Size)
		heroThrottle = float32(fx.throttle)
	}
	if visibleInViewport(heroAt, ship.Size, foundation.ReferenceWidth, foundation.ReferenceHeight) {
		g.drawRotatingObject(g.worldSurface, heroAt, ship.Size, ship.Label, ship.ID, ship.Asset, g.showcaseShipAngle, p.cyan, p, heroThrottle)
	}
	shakeX, shakeY := float32(0), float32(0)
	if fixture.Mining && !g.settings.ReducedEffects {
		if fx := g.miningFXs[miningPairKey(showcaseHeroFXID, asteroid.ID)]; fx != nil {
			shakeX, shakeY = fx.shakeOffset(g.effectTime, g.miningStages[asteroid.ID])
		}
	}
	floatX, floatY := asteroidFloatOffsetFor(asteroid.ID, asteroid.Orbital, g.effectTime, g.settings.ReducedEffects)
	pose := asteroidPose(asteroid.At, floatX, floatY, shakeX, shakeY)
	asteroidAt, studAnchor := pose.Core, pose.Cluster
	if visibleInViewport(asteroidAt, asteroid.Size, foundation.ReferenceWidth, foundation.ReferenceHeight) {
		familyID := g.showcaseFamilyID()
		familyVisual := g.content.asteroidVisuals[familyID]
		if familyVisual == "" {
			familyVisual = asteroid.Asset
		}
		if !g.settings.ReducedEffects {
			intensity := float32(.72)
			if fixture.Mining {
				intensity = 1.02
			}
			pulse := float32(.94 + .06*math.Sin(fxTime*.64+float64(stableVisualHash(asteroid.ID)%6283)/1000))
			g.drawAsteroidGlowAsset(g.worldSurface, asteroidAt, asteroid.Size, familyVisual, familyID, biome.ID, stableVisualHash(asteroid.ID), intensity*pulse)
		}
		for i, offset := range []presentation.Point{
			{X: -118, Y: -34}, {X: 94, Y: 48}, {X: -72, Y: 88}, {X: 142, Y: -82},
		} {
			stoneSize := asteroid.Size * (0.24 + float32(i%3)*0.07)
			visualHash := stableVisualHash(asteroid.ID) ^ uint32(i+1)*0x9e3779b9
			freeX, freeY := asteroidStudFreeOffset(beltStone{size: stoneSize, visualHash: visualHash}, fxTime, g.settings.ReducedEffects)
			stoneAt := presentation.Point{X: studAnchor.X + offset.X + freeX, Y: studAnchor.Y + offset.Y + freeY}
			g.drawAsteroidStudSpriteHashed(g.worldSurface, stoneAt, stoneSize, familyID, biome.ID, visualHash, 1)
		}
		drawTargetIndicator(g.worldSurface, asteroidAt, asteroid.Size, fxTime, g.settings.ReducedEffects, p.cyan)
		if !g.drawAsteroidSprite(g.worldSurface, asteroidAt, asteroid.Size, familyVisual, familyID, biome.ID, asteroid.ID, 0) {
			drawMissingEntity(g.worldSurface, asteroidAt, asteroid.Size, asteroid.Label, p.amber, p.panel, p.text)
		}
	}
	for _, fx := range g.miningFXs {
		stage := fx.stage
		fromCenter := presentation.Point{X: fx.shipX, Y: fx.shipY}
		if shipFX := g.shipFXs[fx.shipID]; shipFX != nil {
			fromCenter.Y += shipFX.bobOffset(ship.Size)
		}
		hardpoints, hardpointCount := miningLaserHardpoints(ship.ID, shipFrame, ship.Size, fx.beamCount)
		to := presentation.Point{X: fx.astX + floatX, Y: fx.astY + floatY}
		if !g.settings.ReducedEffects && fx.mining {
			sx, sy := fx.shakeOffset(g.effectTime, fx.stage)
			to.X += sx
			to.Y += sy
		}
		if !g.settings.ReducedEffects {
			fx.drawSurfaceHeat(g.worldSurface, to.X, to.Y, fx.radius, stage, fxTime)
		}
		if fx.beamAlpha > 0.02 {
			for head := 0; head < hardpointCount; head++ {
				ix, iy := fx.impactAtHead(fxTime, fx.radius, head)
				from := presentation.Point{
					X: fromCenter.X + hardpoints[head][0],
					Y: fromCenter.Y + hardpoints[head][1],
				}
				fx.drawBeam(g.worldSurface, from.X, from.Y, to.X+ix, to.Y+iy, fx.radius, fxTime+float64(head)*.17, float32(fx.beamAlpha))
			}
		}
		fx.drawDebris(g.worldSurface, identity, fromCenter.X, fromCenter.Y)
	}

	if shader := g.assets.shader(fixture.Shader); shader != nil {
		op := &ebiten.DrawRectShaderOptions{}
		op.Images[0] = g.worldSurface
		op.Uniforms = map[string]any{"Time": float32(g.effectTime)}
		canvas.DrawRectShader(foundation.ReferenceWidth, foundation.ReferenceHeight, shader, op)
	} else {
		canvas.DrawImage(g.worldSurface, nil)
	}
	if fixture.Bloom {
		op := &ebiten.DrawImageOptions{Blend: ebiten.BlendLighter}
		op.ColorScale.ScaleAlpha(.14)
		op.GeoM.Translate(2, 1)
		canvas.DrawImage(g.worldSurface, op)
	}
	g.drawForegroundSpaceVeil(canvas, backgroundCamera, transition)
	g.drawWorldVignette(canvas)
	g.drawShowcaseLab(canvas, p, ship, asteroid, biome)

	// The whole lab is authored on the reference canvas; letterbox it into
	// whatever window size is actually in use so nothing is ever clipped.
	scale := math.Min(float64(g.width)/foundation.ReferenceWidth, float64(g.height)/foundation.ReferenceHeight)
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate((float64(g.width)-foundation.ReferenceWidth*scale)/2, (float64(g.height)-foundation.ReferenceHeight*scale)/2)
	screen.DrawImage(canvas, op)
	g.debugUI.Draw(screen)
}

func showcaseBackgroundBiomes() []session.BiomeDefinition {
	return []session.BiomeDefinition{
		{ID: "safe_belt", Name: "Safe Belt", MinDistance: 0, MaxDistance: 6000, ArcDegrees: 360},
		{ID: "crystal_reach", Name: "Crystal Reach", MinDistance: 6000, MaxDistance: 13000, ArcDegrees: 360},
		{ID: "ember_expanse", Name: "Ember Expanse", MinDistance: 13000, MaxDistance: 21000, ArcDegrees: 360},
		{ID: "iron_frontier", Name: "Iron Frontier", MinDistance: 21000, MaxDistance: 30000, ArcDegrees: 360},
		{ID: "ion_bloom", Name: "Ion Bloom", MinDistance: 30000, MaxDistance: 40000, ArcDegrees: 360},
		{ID: "ashfall_verge", Name: "Ashfall Verge", MinDistance: 40000, MaxDistance: 51000, ArcDegrees: 360},
		{ID: "verdigris_shoals", Name: "Verdigris Shoals", MinDistance: 51000, MaxDistance: 63000, ArcDegrees: 360},
		{ID: "eventide_halo", Name: "Eventide Halo", MinDistance: 63000, MaxDistance: 1e9, ArcDegrees: 360},
	}
}

func (g *game) ensureShowcaseSurfaces() {
	if g.worldSurface == nil || g.worldSurface.Bounds().Dx() != foundation.ReferenceWidth || g.worldSurface.Bounds().Dy() != foundation.ReferenceHeight {
		g.worldSurface = ebiten.NewImage(foundation.ReferenceWidth, foundation.ReferenceHeight)
	}
	if g.starsSurface == nil || g.starsSurface.Bounds().Dx() != foundation.ReferenceWidth || g.starsSurface.Bounds().Dy() != foundation.ReferenceHeight {
		g.starsSurface = ebiten.NewImage(foundation.ReferenceWidth, foundation.ReferenceHeight)
		for i, star := range g.scene.Stars {
			if visibleInViewport(star, 4, foundation.ReferenceWidth, foundation.ReferenceHeight) {
				vector.FillCircle(g.starsSurface, star.X, star.Y, float32(1+i%3), color.RGBA{R: 148, G: 190, B: 214, A: 180}, true)
			}
		}
	}
}

// ensureShowcaseCanvas returns the fixed reference-resolution canvas the whole
// lab is composed into before being letterboxed into the actual window.
func (g *game) ensureShowcaseCanvas() *ebiten.Image {
	if g.showcaseCanvas == nil || g.showcaseCanvas.Bounds().Dx() != foundation.ReferenceWidth || g.showcaseCanvas.Bounds().Dy() != foundation.ReferenceHeight {
		g.showcaseCanvas = ebiten.NewImage(foundation.ReferenceWidth, foundation.ReferenceHeight)
	}
	return g.showcaseCanvas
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
	drawGalleryWorldLabel(screen, label, at.X, at.Y+size/2+20, max(180, size*1.8), galleryLabel, 1, galleryTheme.Text)
}

func (g *game) drawRotatingObject(screen *ebiten.Image, at presentation.Point, size float32, label, shipID, logicalAsset string, angle float64, accent color.RGBA, p uiPalette, throttle float32) {
	g.drawRotatingObjectWithTitle(screen, at, size, label, "", shipID, logicalAsset, angle, accent, p, throttle)
}

func (g *game) drawRotatingObjectWithTitle(screen *ebiten.Image, at presentation.Point, size float32, label, title, shipID, logicalAsset string, angle float64, accent color.RGBA, p uiPalette, throttle float32) {
	sprite := g.assets.rotatingSprite(logicalAsset)
	if sprite == nil {
		g.drawPresentationObject(screen, at, size, label, logicalAsset, accent, p)
		g.drawShipTitle(screen, at, size, title, p)
		return
	}
	frameIdx := angleToFrame(angle)
	img := sprite.Frame(frameIdx)
	bounds := img.Bounds()
	scale := float64(size) / float64(max(bounds.Dx(), bounds.Dy()))

	if shipAssetFor(logicalAsset) && g.assets.shader(ShipShaderPath) != nil {
		processed := g.applyShipShader(shipID, logicalAsset, frameIdx, img, g.effectTime, throttle)
		if processed != nil {
			op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
			op.GeoM.Translate(-float64(bounds.Dx())/2, -float64(bounds.Dy())/2)
			op.GeoM.Scale(scale, scale)
			op.GeoM.Translate(float64(at.X), float64(at.Y))
			screen.DrawImage(processed, op)
			drawGalleryWorldLabel(screen, label, at.X, at.Y+size/2+20, max(180, size*1.8), galleryLabel, 1, galleryTheme.Text)
			g.drawShipTitle(screen, at, size, title, p)
			return
		}
	}

	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Translate(-float64(bounds.Dx())/2, -float64(bounds.Dy())/2)
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(float64(at.X), float64(at.Y))
	screen.DrawImage(img, op)
	drawGalleryWorldLabel(screen, label, at.X, at.Y+size/2+20, max(180, size*1.8), galleryLabel, 1, galleryTheme.Text)
	g.drawShipTitle(screen, at, size, title, p)
}

func (g *game) drawShipTitle(screen *ebiten.Image, at presentation.Point, size float32, title string, p uiPalette) {
	if strings.TrimSpace(title) == "" {
		return
	}
	title = elide(strings.ToUpper(strings.TrimSpace(title)), 24)
	drawGalleryWorldLabel(screen, "· "+title+" ·", at.X, at.Y-size/2-14, max(160, size*1.6), galleryCaption, 1, galleryTheme.Warning)
}

func (g *game) applyShipShader(shipID, logicalAsset string, frameIdx int, img *ebiten.Image, time float64, throttle float32) *ebiten.Image {
	fw, fh := img.Bounds().Dx(), img.Bounds().Dy()
	ship, _ := g.ship(shipID)
	variationID := ship.DefaultVisualVariationID
	if g.showcase != nil && len(ship.VisualVariations) > 0 {
		g.showcaseVariation = min(max(0, g.showcaseVariation), len(ship.VisualVariations)-1)
		variationID = ship.VisualVariations[g.showcaseVariation].ID
	}
	key := shipSurfaceKey{shipID: shipID, logicalAsset: logicalAsset, variationID: variationID, width: fw, height: fh}
	result := g.assets.shipSurfaces[key]
	if result == nil {
		result = ebiten.NewImage(fw, fh)
		g.assets.shipSurfaces[key] = result
	}

	var normalFrame *ebiten.Image
	if normalSprite := g.assets.rotatingSprite(normalMapPath(logicalAsset)); normalSprite != nil {
		normalFrame = normalSprite.Frame(frameIdx)
	}

	op := &ebiten.DrawRectShaderOptions{}
	uniforms := shipUniforms(ship, variationID)
	uniforms["Time"] = float32(time)
	uniforms["Throttle"] = throttle
	op.Uniforms = uniforms
	op.Images[0] = img
	if normalFrame != nil {
		op.Images[1] = normalFrame
	} else {
		uniforms["NormalMapOn"] = float32(0)
	}
	shader := g.assets.shader(ShipShaderPath)
	if shader != nil {
		result.Clear()
		result.DrawRectShader(fw, fh, shader, op)
	}
	return result
}

type shipSurfaceKey struct {
	shipID, logicalAsset, variationID string
	width, height                     int
}

// drawShipPresentationIcon uses the same shader and normal-map path as the
// in-world ship. Station surfaces provide their own text and framing.
func (g *game) drawShipPresentationIcon(screen *ebiten.Image, at presentation.Point, size float32, ship session.ShipDefinition, accent color.RGBA, p uiPalette) {
	if g.assets == nil {
		drawMissingEntity(screen, at, size, ship.Name, accent, p.panel, p.text)
		return
	}
	sprite := g.assets.rotatingSprite(ship.Visual)
	if sprite == nil || g.assets.shader(ShipShaderPath) == nil {
		g.drawPresentationIcon(screen, at, size, ship.Visual, accent, p)
		return
	}
	img := sprite.Frame(0)
	processed := g.applyShipShader(ship.ID, ship.Visual, 0, img, g.effectTime, 0)
	if processed == nil {
		g.drawPresentationIcon(screen, at, size, ship.Visual, accent, p)
		return
	}
	size = shipPreviewSize(size, ship.ID)
	bounds := processed.Bounds()
	scale := float64(size) / float64(max(bounds.Dx(), bounds.Dy()))
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Translate(-float64(bounds.Dx())/2, -float64(bounds.Dy())/2)
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(float64(at.X), float64(at.Y))
	screen.DrawImage(processed, op)
}

// drawPresentationIcon renders an object without the world-space label. Modal
// layouts own their labels and must not inherit the placeholder's fixed label
// baseline, which previously caused profile and hangar text collisions.
func (g *game) drawPresentationIcon(screen *ebiten.Image, at presentation.Point, size float32, logicalAsset string, accent color.RGBA, p uiPalette) {
	if sprite := g.assets.rotatingSprite(logicalAsset); sprite != nil {
		img := sprite.Frame(0)
		bounds := img.Bounds()
		scale := float64(size) / float64(max(bounds.Dx(), bounds.Dy()))
		op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		op.GeoM.Translate(-float64(bounds.Dx())/2, -float64(bounds.Dy())/2)
		op.GeoM.Scale(scale, scale)
		op.GeoM.Translate(float64(at.X), float64(at.Y))
		screen.DrawImage(img, op)
		return
	}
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
	panel := rectangle{x: 54, y: 46, width: 820, height: 150}
	fillPanel(screen, panel, p.panel, p.cyanSoft)
	drawText(screen, "PRESENTATION LAB", 84, 72, 2.0, p.text)
	drawText(screen, "OFFLINE · SAME AUTHORED OBJECTS + EFFECT PATHS AS CONNECTED PLAY", 84, 116, 1.0, p.cyan)
	drawText(screen, ship.Label+"  /  "+asteroid.Label+"  /  "+biome.Name, 84, 154, .98, p.text)
	state := showcaseHUDFor(g.showcase.UIState)
	status := rectangle{x: 54, y: 1080, width: 620, height: 300}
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
	drawText(screen, "FIXTURE VALUES · SHOWCASE ONLY", float64(status.x+26), float64(status.y+260), .9, p.muted)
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
