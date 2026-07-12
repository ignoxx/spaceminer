// Package ebitenapp renders presentation scenes with Ebitengine.
package ebitenapp

import (
	"context"
	"fmt"
	"image/color"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	text "github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"golang.org/x/image/font/basicfont"

	gameclient "github.com/ignoxx/spaceminer/internal/client"
	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/foundation"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/presentation"
	"github.com/ignoxx/spaceminer/internal/session"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

var fallbackFace = text.NewGoXFace(basicfont.Face7x13)

type rectangle struct{ x, y, width, height float32 }

var (
	identityPanel = rectangle{x: 72, y: 64, width: 700, height: 182}
)

type game struct {
	scene               presentation.Scene
	session             *gameclient.GameSession
	input               gameclient.DestinationInput
	flights             map[string]*gameclient.Flight
	asteroids           map[string]asteroidView
	content             sessionContent
	credits             uint64
	personalMap         exploration.Map
	travel              gameclient.TravelPresentation
	chat                []*spaceminerpb.ChatMessage
	chatInput           string
	chatTyping          bool
	selectedChatAccount string
	activeMutes         []*spaceminerpb.ActiveMute
}

type sessionContent struct {
	asteroidFamilies map[string]string
	biomes           []session.BiomeDefinition
	world            session.WorldDefinition
}

type asteroidView struct {
	state      *spaceminerpb.AsteroidState
	receivedAt time.Time
}

// Run opens a desktop window and draws the supplied renderer-neutral scene.
func Run(scene presentation.Scene, window foundation.Window) error {
	if err := window.Validate(); err != nil {
		return err
	}
	ebiten.SetWindowSize(window.Width, window.Height)
	ebiten.SetWindowTitle(window.Title)
	if window.Positioned {
		ebiten.SetWindowPosition(window.X, window.Y)
	}
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	return ebiten.RunGame(&game{scene: scene})
}

func RunConnected(scene presentation.Scene, window foundation.Window, session *gameclient.GameSession) error {
	if err := window.Validate(); err != nil {
		return err
	}
	ebiten.SetWindowSize(window.Width, window.Height)
	ebiten.SetWindowTitle(window.Title)
	if window.Positioned {
		ebiten.SetWindowPosition(window.X, window.Y)
	}
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	initialPosition := movement.Point{X: float64(session.Initial.World.X), Y: float64(session.Initial.World.Y)}
	flights := map[string]*gameclient.Flight{
		session.Initial.World.PlayerShipID: {State: movement.State{Position: initialPosition, Destination: initialPosition, UpdatedAt: time.Now()}},
	}
	families := make(map[string]string, len(session.Initial.Content.AsteroidFamilies))
	for _, family := range session.Initial.Content.AsteroidFamilies {
		families[family.ID] = family.Name
	}
	chat := make([]*spaceminerpb.ChatMessage, len(session.Initial.RecentChat))
	for i, m := range session.Initial.RecentChat {
		chat[i] = &spaceminerpb.ChatMessage{Id: m.ID, TimestampMillis: m.Timestamp.UnixMilli(), DisplayName: m.DisplayName, AccountId: m.AccountID, Text: m.Text}
	}
	return ebiten.RunGame(&game{
		scene: scene, session: session, input: gameclient.NewDestinationInput(), flights: flights,
		asteroids: make(map[string]asteroidView), content: sessionContent{asteroidFamilies: families, biomes: session.Initial.Content.Biomes, world: session.Initial.Content.World}, credits: session.Initial.Progression.Credits, personalMap: session.Initial.PersonalMap.Clone(), chat: chat,
	})
}

func (g *game) Update() error {
	if g.session == nil {
		return nil
	}
	now := time.Now()
	for {
		select {
		case event, ok := <-g.session.Events:
			if !ok {
				return fmt.Errorf("game server connection closed")
			}
			if event.Recovery != nil {
				g.flights = make(map[string]*gameclient.Flight)
				g.asteroids = make(map[string]asteroidView)
				for _, update := range event.Recovery.Interest.Entities {
					start, destination := movement.Dequantize(update.Start.X, update.Start.Y), movement.Dequantize(update.Destination.X, update.Destination.Y)
					g.flights[update.ShipId] = &gameclient.Flight{State: movement.State{Position: start, Destination: destination, Speed: float64(update.Speed) / movement.UnitsPerWireUnit, UpdatedAt: time.UnixMilli(update.ServerTimeMillis)}}
				}
				for _, asteroid := range event.Recovery.Interest.Asteroids {
					g.asteroids[asteroid.AsteroidId] = asteroidView{state: asteroid, receivedAt: now}
				}
				if event.Recovery.Progression != nil {
					g.credits = event.Recovery.Progression.Credits
				}
				if event.Recovery.PersonalMap != nil {
					g.personalMap = personalMapFromWire(event.Recovery.PersonalMap)
				}
				g.session.AcknowledgeRecovery()
				continue
			}
			if event.LeftEntityID != "" {
				delete(g.flights, event.LeftEntityID)
				delete(g.asteroids, event.LeftEntityID)
				continue
			}
			if event.Asteroid != nil {
				g.asteroids[event.Asteroid.AsteroidId] = asteroidView{state: event.Asteroid, receivedAt: now}
				continue
			}
			if event.PublicContent != nil {
				g.content.asteroidFamilies = make(map[string]string, len(event.PublicContent.AsteroidFamilies))
				for _, family := range event.PublicContent.AsteroidFamilies {
					g.content.asteroidFamilies[family.ID] = family.Name
				}
				g.content.biomes = event.PublicContent.Biomes
				g.content.world = event.PublicContent.World
				continue
			}
			if event.Progression != nil {
				g.credits = event.Progression.Credits
				continue
			}
			if event.PersonalMap != nil {
				g.personalMap = personalMapFromWire(event.PersonalMap)
				continue
			}
			if event.ChatMessage != nil {
				g.chat = append(g.chat, event.ChatMessage)
				if len(g.chat) > 100 {
					g.chat = g.chat[len(g.chat)-100:]
				}
				continue
			}
			if event.ActiveMutes != nil {
				g.activeMutes = event.ActiveMutes.Mutes
				continue
			}
			update := event.Movement
			if update == nil {
				continue
			}
			start, destination := movement.Dequantize(update.Start.X, update.Start.Y), movement.Dequantize(update.Destination.X, update.Destination.Y)
			state := movement.State{Position: start, Destination: destination, Speed: float64(update.Speed) / movement.UnitsPerWireUnit, UpdatedAt: time.UnixMilli(update.ServerTimeMillis)}
			flight := g.flights[update.ShipId]
			if flight == nil {
				flight = &gameclient.Flight{}
				g.flights[update.ShipId] = flight
			}
			flight.Correct(state, now)
			if update.ShipId == g.session.Initial.World.PlayerShipID {
				g.travel.ApplyAuthoritative(update)
			}
		default:
			goto input
		}
	}
input:
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
		if g.chatTyping && strings.TrimSpace(g.chatInput) != "" {
			if err := g.session.PublishChat(context.Background(), g.chatInput); err != nil {
				return err
			}
			g.chatInput = ""
		}
		g.chatTyping = !g.chatTyping
		return nil
	}
	if g.chatTyping {
		g.chatInput += string(ebiten.AppendInputChars(nil))
		if inpututil.IsKeyJustPressed(ebiten.KeyBackspace) && len(g.chatInput) > 0 {
			_, n := utf8.DecodeLastRuneInString(g.chatInput)
			g.chatInput = g.chatInput[:len(g.chatInput)-n]
		}
		return nil
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyL) {
		_ = g.session.ListActiveMutes(context.Background())
	}
	if g.selectedChatAccount != "" && inpututil.IsKeyJustPressed(ebiten.KeyM) {
		_ = g.session.MuteChatAccount(context.Background(), g.selectedChatAccount, 10*time.Minute)
	}
	if g.selectedChatAccount != "" && inpututil.IsKeyJustPressed(ebiten.KeyU) {
		_ = g.session.UnmuteChatAccount(context.Background(), g.selectedChatAccount)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) && g.travel.ActiveAutopilot != nil {
		if err := g.session.StopAutopilot(context.Background()); err != nil {
			return err
		}
	}
	x, y := ebiten.CursorPosition()
	camera := g.camera(now)
	world := camera.ScreenToWorld(presentation.Point{X: float32(x), Y: float32(y)})
	pressed := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
	if pressed && x < 520 && y > 560 {
		index := len(g.chat) - 1 - (720-y)/18
		if index >= 0 && index < len(g.chat) {
			g.selectedChatAccount = g.chat[index].AccountId
			return nil
		}
	}
	if pressed && x < 520 && y >= 430 && y < 540 {
		index := (y - 448) / 18
		if index >= 0 && index < len(g.activeMutes) {
			g.selectedChatAccount = g.activeMutes[index].AccountId
			return nil
		}
	}
	overInteractive := interactiveAt(float32(x), float32(y), g.scene)
	if pressed && !overInteractive {
		if savedID, hit := savedDestinationAt(world, g.personalMap.Destinations, 28); hit {
			if g.travel.SelectSaved(g.personalMap, savedID) {
				if err := g.session.StartAutopilot(context.Background(), savedID); err != nil {
					return err
				}
			}
			overInteractive = true
		}
	}
	if pressed && !overInteractive {
		if asteroidID, hit := asteroidAt(world, g.asteroids, now, 28); hit {
			if err := g.session.SelectTarget(context.Background(), asteroidID); err != nil {
				return err
			}
			overInteractive = true
		}
	}
	point, send := g.input.Update(pressed, ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft), world, overInteractive, now)
	if send {
		g.travel.ActiveAutopilot = nil
		ordinary := point
		g.travel.OrdinaryDestination = &ordinary
		flight := g.flights[g.session.Initial.World.PlayerShipID]
		if flight == nil {
			flight = &gameclient.Flight{}
			g.flights[g.session.Initial.World.PlayerShipID] = flight
		}
		flight.Predict(point, 120, now)
		if err := g.session.SendMoveTo(context.Background(), point); err != nil {
			return err
		}
	}
	return nil
}

func (g *game) camera(now time.Time) presentation.Camera {
	center := movement.Point{}
	if flight := g.flights[g.session.Initial.World.PlayerShipID]; flight != nil {
		center = flight.State.At(now).Position
	}
	return presentation.NewCamera(center, foundation.ReferenceWidth, foundation.ReferenceHeight)
}

func asteroidAt(world movement.Point, asteroids map[string]asteroidView, now time.Time, radius float64) (string, bool) {
	closest, closestDistance := "", radius
	for id, asteroid := range asteroids {
		position := gameclient.PredictedAsteroidPosition(asteroid.state, asteroid.receivedAt, now)
		distance := math.Hypot(world.X-position.X, world.Y-position.Y)
		if distance <= closestDistance {
			closest, closestDistance = id, distance
		}
	}
	return closest, closest != ""
}

func savedDestinationAt(world movement.Point, destinations map[string]exploration.SavedCoordinate, radius float64) (string, bool) {
	closest, closestDistance := "", radius
	for id, saved := range destinations {
		distance := math.Hypot(world.X-saved.Point.X, world.Y-saved.Point.Y)
		if distance <= closestDistance {
			closest, closestDistance = id, distance
		}
	}
	return closest, closest != ""
}

func personalMapFromWire(value *spaceminerpb.PersonalMap) exploration.Map {
	result := exploration.NewMap()
	for _, tile := range value.RevealedTiles {
		result.Tiles[exploration.Tile{X: tile.X, Y: tile.Y}] = struct{}{}
	}
	for _, id := range value.DiscoveredBiomeIds {
		result.Biomes[id] = struct{}{}
	}
	for _, saved := range value.Destinations {
		if saved.Coordinate != nil {
			result.Destinations[saved.Id] = exploration.SavedCoordinate{ID: saved.Id, Label: saved.Label, Point: movement.Dequantize(saved.Coordinate.X, saved.Coordinate.Y)}
		}
	}
	for _, saved := range value.Markers {
		if saved.Coordinate != nil {
			result.Markers[saved.Id] = exploration.SavedCoordinate{ID: saved.Id, Label: saved.Label, Point: movement.Dequantize(saved.Coordinate.X, saved.Coordinate.Y)}
		}
	}
	return result
}

func interactiveAt(x, y float32, scene presentation.Scene) bool {
	if identityPanel.contains(x, y) {
		return true
	}
	for _, object := range scene.Placeholders {
		half := object.Size / 2
		if x >= object.At.X-half && x <= object.At.X+half && y >= object.At.Y-half && y <= object.At.Y+half {
			return true
		}
	}
	return false
}

func (r rectangle) contains(x, y float32) bool {
	return x >= r.x && x <= r.x+r.width && y >= r.y && y <= r.y+r.height
}

func fillPanel(screen *ebiten.Image, panel rectangle, fill, stroke color.RGBA) {
	vector.FillRect(screen, panel.x, panel.y, panel.width, panel.height, fill, false)
	vector.StrokeRect(screen, panel.x, panel.y, panel.width, panel.height, 3, stroke, true)
}

func (g *game) Layout(_, _ int) (int, int) {
	return foundation.ReferenceWidth, foundation.ReferenceHeight
}

func (g *game) Draw(screen *ebiten.Image) {
	palette := struct {
		space, star, cyan, cyanSoft, amber, panel, text, muted color.RGBA
	}{
		space:    color.RGBA{R: 4, G: 9, B: 20, A: 255},
		star:     color.RGBA{R: 148, G: 190, B: 214, A: 180},
		cyan:     color.RGBA{R: 72, G: 224, B: 226, A: 255},
		cyanSoft: color.RGBA{R: 31, G: 101, B: 119, A: 190},
		amber:    color.RGBA{R: 255, G: 183, B: 77, A: 255},
		panel:    color.RGBA{R: 9, G: 24, B: 43, A: 232},
		text:     color.RGBA{R: 224, G: 242, B: 246, A: 255},
		muted:    color.RGBA{R: 125, G: 158, B: 173, A: 255},
	}

	screen.Fill(palette.space)
	for i, star := range g.scene.Stars {
		radius := float32(1 + i%3)
		vector.FillCircle(screen, star.X, star.Y, radius, palette.star, true)
	}

	for _, object := range g.scene.Placeholders {
		drawPlaceholder(screen, object, palette.amber, palette.panel, palette.text)
	}
	if g.session == nil {
		g.drawShowcaseHUD(screen, palette)
		return
	}

	now := time.Now()
	if !g.session.InputEnabled() {
		return
	}
	camera := g.camera(now)
	station := movement.Point{X: g.content.world.StationX, Y: g.content.world.StationY}
	stationAt := camera.WorldToScreen(station)
	vector.StrokeCircle(screen, stationAt.X, stationAt.Y, float32(g.content.world.SafeZoneRadius*camera.Scale), 4, palette.cyanSoft, true)
	drawMissingEntity(screen, stationAt, 80, g.content.world.StationName, palette.cyan, palette.panel, palette.text)
	for id, flight := range g.flights {
		state := flight.State.At(now)
		at := camera.WorldToScreen(state.Position)
		clr := palette.cyan
		if id != g.session.Initial.World.PlayerShipID {
			clr = palette.amber
		}
		drawMissingEntity(screen, at, 56, "SHIP", clr, palette.panel, palette.text)
	}
	for _, asteroid := range g.asteroids {
		position := gameclient.PredictedAsteroidPosition(asteroid.state, asteroid.receivedAt, now)
		label := g.content.asteroidFamilies[asteroid.state.FamilyId]
		if label == "" {
			label = "ASTEROID"
		}
		drawMissingEntity(screen, camera.WorldToScreen(position), 44, label, palette.amber, palette.panel, palette.text)
	}
	vector.FillRect(screen, 12, 552, 520, 156, palette.panel, false)
	if len(g.activeMutes) > 0 {
		vector.FillRect(screen, 12, 420, 520, 124, palette.panel, false)
		drawText(screen, "ACTIVE MUTES (click, then U)", 20, 438, 1, palette.cyan)
		for i, m := range g.activeMutes {
			if i == 5 {
				break
			}
			drawText(screen, m.DisplayName+"  "+time.UnixMilli(m.ExpiresAtMillis).Format("15:04"), 20, float64(456+i*18), 1, palette.text)
		}
	}
	start := max(0, len(g.chat)-7)
	for i, m := range g.chat[start:] {
		prefix := ""
		if m.AccountId == g.selectedChatAccount {
			prefix = "> "
		}
		drawText(screen, prefix+m.DisplayName+": "+m.Text, 20, float64(570+i*18), 1, palette.text)
	}
	composer := "ENTER to chat"
	if g.chatTyping {
		composer = "> " + g.chatInput
	}
	drawText(screen, composer, 20, 700, 1, palette.cyan)
	for id, saved := range g.personalMap.Destinations {
		label := "SAVED " + id
		accent := palette.muted
		if g.travel.SelectedSaved != nil && g.travel.SelectedSaved.ID == id {
			accent = palette.amber
		}
		drawMissingEntity(screen, camera.WorldToScreen(saved.Point), 26, label, accent, palette.panel, palette.text)
	}
	if g.travel.ActiveAutopilot != nil {
		drawMissingEntity(screen, camera.WorldToScreen(*g.travel.ActiveAutopilot), 34, "AUTOPILOT", palette.cyan, palette.panel, palette.text)
	} else if g.travel.OrdinaryDestination != nil {
		drawMissingEntity(screen, camera.WorldToScreen(*g.travel.OrdinaryDestination), 30, "DESTINATION", palette.amber, palette.panel, palette.text)
	}

	// Authoritative HUD values remain in screen space.
	fillPanel(screen, identityPanel, palette.panel, palette.cyanSoft)
	drawText(screen, g.session.Initial.Identity.DisplayName, 110, 98, 3.2, palette.text)
	drawText(screen, fmt.Sprintf("CREDITS  %d", g.credits), 112, 168, 2.0, palette.cyan)
	position := movement.Point{}
	if flight := g.flights[g.session.Initial.World.PlayerShipID]; flight != nil {
		position = flight.State.At(now).Position
	}
	biome := biomeAt(position, g.content.world, g.content.biomes)
	zone := "DEEP SPACE"
	if math.Hypot(position.X-station.X, position.Y-station.Y) <= g.content.world.SafeZoneRadius {
		zone = "SAFE ZONE"
	}
	drawText(screen, fmt.Sprintf("%s  |  %s  |  BOUNDARY %.0f GU", biome.Name, zone, g.content.world.SafeZoneRadius), 112, 214, 1.5, palette.amber)
}

func biomeAt(position movement.Point, world session.WorldDefinition, biomes []session.BiomeDefinition) session.BiomeDefinition {
	dx, dy := position.X-world.StationX, position.Y-world.StationY
	distance := math.Hypot(dx, dy)
	direction := math.Mod(math.Atan2(dy, dx)*180/math.Pi+360, 360)
	for _, biome := range biomes {
		if distance < biome.MinDistance || distance >= biome.MaxDistance {
			continue
		}
		delta := math.Abs(math.Mod(direction-biome.DirectionDegrees+540, 360) - 180)
		if biome.ArcDegrees == 360 || delta < biome.ArcDegrees/2 || (delta == biome.ArcDegrees/2 && direction <= biome.DirectionDegrees) {
			return biome
		}
	}
	return session.BiomeDefinition{Name: "UNCHARTED"}
}

func (g *game) drawShowcaseHUD(screen *ebiten.Image, palette struct {
	space, star, cyan, cyanSoft, amber, panel, text, muted color.RGBA
}) {
	fillPanel(screen, identityPanel, palette.panel, palette.cyanSoft)
	drawText(screen, "SPACEMINER", 110, 98, 3.2, palette.text)
	drawText(screen, g.scene.Mode, 112, 168, 2.0, palette.cyan)
	vector.FillRect(screen, 1885, 64, 603, 142, palette.panel, false)
	vector.StrokeRect(screen, 1885, 64, 603, 142, 3, palette.cyanSoft, true)
	drawText(screen, "PLACEHOLDER ASSETS ACTIVE", 1925, 100, 1.8, palette.amber)
	drawText(screen, "DETERMINISTIC PRESENTATION FIXTURE", 1925, 154, 1.4, palette.muted)
}

func drawMissingEntity(screen *ebiten.Image, at presentation.Point, size float32, label string, accent, panel, textColor color.RGBA) {
	drawPlaceholder(screen, presentation.PlaceholderObject{Label: label, At: at, Size: size}, accent, panel, textColor)
}

func drawPlaceholder(screen *ebiten.Image, object presentation.PlaceholderObject, accent, panel, textColor color.RGBA) {
	half := object.Size / 2
	x := object.At.X - half
	y := object.At.Y - half
	vector.FillRect(screen, x, y, object.Size, object.Size, panel, false)
	vector.StrokeRect(screen, x, y, object.Size, object.Size, 5, accent, true)
	vector.StrokeLine(screen, x+16, y+16, x+object.Size-16, y+object.Size-16, 4, accent, true)
	vector.StrokeLine(screen, x+object.Size-16, y+16, x+16, y+object.Size-16, 4, accent, true)
	drawText(screen, object.Label, float64(x), float64(y+object.Size+22), 1.5, textColor)
}

func drawBar(screen *ebiten.Image, x, y, width, height float32, value float32, fill, track color.RGBA) {
	vector.FillRect(screen, x, y, width, height, track, false)
	vector.FillRect(screen, x, y, width*value, height, fill, false)
}

func drawText(screen *ebiten.Image, value string, x, y, scale float64, clr color.RGBA) {
	op := &text.DrawOptions{}
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(float64(x), float64(y))
	op.ColorScale.ScaleWithColor(clr)
	text.Draw(screen, value, fallbackFace, op)
}

func MissingAssetMessage(path string) string {
	return fmt.Sprintf("missing asset %q; using explicit placeholder", path)
}
