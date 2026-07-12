// Package ebitenapp renders presentation scenes with Ebitengine.
package ebitenapp

import (
	"context"
	"fmt"
	"image/color"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	text "github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"golang.org/x/image/font/basicfont"

	gameclient "github.com/ignoxx/spaceminer/internal/client"
	"github.com/ignoxx/spaceminer/internal/foundation"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/presentation"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

var fallbackFace = text.NewGoXFace(basicfont.Face7x13)

type rectangle struct{ x, y, width, height float32 }

var (
	identityPanel = rectangle{x: 72, y: 64, width: 700, height: 182}
	statusPanel   = rectangle{x: 72, y: 1190, width: 760, height: 178}
)

type game struct {
	scene     presentation.Scene
	session   *gameclient.GameSession
	input     gameclient.DestinationInput
	flights   map[string]*gameclient.Flight
	asteroids map[string]asteroidView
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
	return ebiten.RunGame(&game{scene: scene, session: session, input: gameclient.NewDestinationInput(), flights: make(map[string]*gameclient.Flight), asteroids: make(map[string]asteroidView)})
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
			if event.LeftEntityID != "" {
				delete(g.flights, event.LeftEntityID)
				delete(g.asteroids, event.LeftEntityID)
				continue
			}
			if event.Asteroid != nil {
				g.asteroids[event.Asteroid.AsteroidId] = asteroidView{state: event.Asteroid, receivedAt: now}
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
		default:
			goto input
		}
	}
input:
	x, y := ebiten.CursorPosition()
	world := movement.Point{X: float64(x), Y: float64(y)}
	pressed := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
	point, send := g.input.Update(pressed, ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft), world, interactiveAt(float32(x), float32(y), g.scene), now)
	if send {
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

func interactiveAt(x, y float32, scene presentation.Scene) bool {
	if identityPanel.contains(x, y) || statusPanel.contains(x, y) {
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

	// The station is a calm landmark, not gameplay geometry.
	vector.FillCircle(screen, 590, 710, 112, color.RGBA{R: 12, G: 48, B: 66, A: 255}, true)
	vector.StrokeCircle(screen, 590, 710, 155, 7, palette.cyanSoft, true)
	vector.StrokeCircle(screen, 590, 710, 205, 3, palette.cyanSoft, true)
	vector.StrokeLine(screen, 385, 710, 795, 710, 3, palette.cyanSoft, true)
	vector.StrokeLine(screen, 590, 505, 590, 915, 3, palette.cyanSoft, true)
	drawText(screen, "STATION / SAFE ZONE", 430, 970, 2.2, palette.cyan)

	for _, object := range g.scene.Placeholders {
		drawPlaceholder(screen, object, palette.amber, palette.panel, palette.text)
	}
	for id, flight := range g.flights {
		state := flight.State.At(time.Now())
		clr := palette.cyan
		if g.session != nil && id != g.session.Initial.World.PlayerShipID {
			clr = palette.amber
		}
		vector.FillCircle(screen, float32(state.Position.X), float32(state.Position.Y), 28, clr, true)
	}
	for _, asteroid := range g.asteroids {
		position := gameclient.PredictedAsteroidPosition(asteroid.state, asteroid.receivedAt, time.Now())
		vector.FillCircle(screen, float32(position.X), float32(position.Y), 22, palette.amber, true)
	}

	// Immediate-mode HUD panels are edge-anchored on the reference canvas.
	fillPanel(screen, identityPanel, palette.panel, palette.cyanSoft)
	drawText(screen, "SPACEMINER", 110, 98, 3.2, palette.text)
	drawText(screen, g.scene.Mode, 112, 168, 2.0, palette.cyan)

	fillPanel(screen, statusPanel, palette.panel, palette.cyanSoft)
	drawText(screen, "HULL", 112, 1225, 1.8, palette.muted)
	drawBar(screen, 250, 1227, 500, 24, 0.82, palette.cyan, palette.cyanSoft)
	drawText(screen, "ENERGY", 112, 1288, 1.8, palette.muted)
	drawBar(screen, 250, 1290, 500, 24, 0.64, palette.amber, palette.cyanSoft)

	vector.FillRect(screen, 1885, 64, 603, 142, palette.panel, false)
	vector.StrokeRect(screen, 1885, 64, 603, 142, 3, palette.cyanSoft, true)
	drawText(screen, "PLACEHOLDER ASSETS ACTIVE", 1925, 100, 1.8, palette.amber)
	drawText(screen, "DETERMINISTIC PRESENTATION FIXTURE", 1925, 154, 1.4, palette.muted)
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
