package htmluiprototype

import (
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

type App struct {
	Runtime         *Runtime
	width, height   int
	variant         string
	mining          bool
	capturePath     string
	captureComplete bool
	drawCount       int
	stars           []worldStar
	started         time.Time
}

type worldStar struct{ X, Y, Radius, Alpha float32 }

func NewApp(htmlPath, cssPath string, width, height int, variant, capturePath string) (*App, error) {
	model := map[string]string{
		"credits": "18,420", "hull": "82", "energy": "61", "radiation": "18", "cargo": "18", "asteroid_hp": "64",
		"mining_action": "Begin mining", "engine_status": "live authoring",
	}
	runtime, err := NewRuntime(htmlPath, cssPath, width, height, model)
	if err != nil {
		return nil, err
	}
	app := &App{Runtime: runtime, width: width, height: height, capturePath: capturePath, started: time.Now()}
	for index := 0; index < 150; index++ {
		x := fract(float32(math.Sin(float64(index+1)*12.9898) * 43758.5453))
		y := fract(float32(math.Sin(float64(index+7)*78.233) * 24634.6345))
		app.stars = append(app.stars, worldStar{X: x, Y: y, Radius: .4 + fract(x*91.7)*1.4, Alpha: .22 + fract(y*73.1)*.6})
	}
	app.setVariant(variant)
	runtime.OnAction = app.action
	return app, nil
}

func (a *App) Layout(outsideWidth, outsideHeight int) (int, int) {
	a.width, a.height = max(800, outsideWidth), max(450, outsideHeight)
	a.Runtime.SetSize(a.width, a.height)
	return a.width, a.height
}

func (a *App) Update() error {
	if a.captureComplete {
		return ebiten.Termination
	}
	if err := a.Runtime.Update(); err != nil {
		return err
	}
	return nil
}

func (a *App) Draw(screen *ebiten.Image) {
	a.drawWorld(screen)
	a.Runtime.Draw(screen)
	a.drawCount++
	// Let glyph and vector caches warm before a deterministic readback. Besides
	// producing representative timings, this avoids capturing a partially
	// populated first software-rendered frame in headless environments.
	if a.capturePath != "" && !a.captureComplete && a.drawCount >= 3 {
		if err := capturePNG(screen, a.capturePath); err != nil {
			a.Runtime.LastError = err
		}
		a.captureComplete = true
	}
}

func (a *App) action(action string, node *Node) {
	switch action {
	case "variant-a", "variant-b", "variant-c":
		a.setVariant(action)
	case "toggle-mining":
		a.mining = !a.mining
		a.Runtime.SetModel("mining_action", choose(a.mining, "Stop mining", "Begin mining"))
		if target := a.Runtime.Document.ByID["app"]; target != nil {
			if a.mining {
				target.AddClass("is-mining")
			} else {
				target.RemoveClass("is-mining")
			}
		}
	case "open-settings":
		if modal := a.Runtime.Document.ByID["settings-modal"]; modal != nil {
			modal.RemoveClass("hidden")
			a.Runtime.Refresh()
		}
	case "close-settings":
		if modal := a.Runtime.Document.ByID["settings-modal"]; modal != nil {
			modal.AddClass("hidden")
			a.Runtime.Refresh()
		}
	case "send-chat":
		if node.Tag == "input" {
			node.SetAttr("value", "")
		} else {
			for _, id := range []string{"chat-a", "chat-b", "chat-c"} {
				if field := a.Runtime.Document.ByID[id]; field != nil && field.Attr("value") != "" {
					field.SetAttr("value", "")
					break
				}
			}
		}
		a.Runtime.SetModel("engine_status", "message sent")
	case "clear-target":
		a.Runtime.SetModel("asteroid_hp", "0")
	case "open-map":
		a.Runtime.SetModel("engine_status", "map action dispatched")
	}
}

func (a *App) setVariant(variant string) {
	if variant != "variant-b" && variant != "variant-c" {
		variant = "variant-a"
	}
	a.variant = variant
	if a.Runtime == nil || a.Runtime.Document == nil {
		return
	}
	if root := a.Runtime.Document.ByID["app"]; root != nil {
		root.RemoveClass("variant-a")
		root.RemoveClass("variant-b")
		root.RemoveClass("variant-c")
		root.AddClass(variant)
	}
	a.Runtime.Refresh()
}

// ShowSettings opens the authored control gallery for deterministic captures
// and embedding tests. Normal users reach the same state through data-action.
func (a *App) ShowSettings() {
	if modal := a.Runtime.Document.ByID["settings-modal"]; modal != nil {
		modal.RemoveClass("hidden")
		a.Runtime.Refresh()
	}
}

func (a *App) drawWorld(screen *ebiten.Image) {
	w, h := float32(a.width), float32(a.height)
	screen.Fill(color.NRGBA{R: 3, G: 9, B: 15, A: 255})
	for index := 0; index < 34; index++ {
		t := float32(index) / 33
		clr := color.NRGBA{R: uint8(7 + 9*t), G: uint8(17 + 15*t), B: uint8(29 + 20*t), A: uint8(18 * (1 - t))}
		vector.FillCircle(screen, w*.58, h*.38, w*(.12+t*.62), clr, true)
	}
	for _, star := range a.stars {
		pulse := .78 + .22*float32(math.Sin(float64(star.X*19+float32(time.Since(a.started).Seconds())*.15)))
		vector.FillCircle(screen, star.X*w, star.Y*h, star.Radius, color.NRGBA{R: 170, G: 217, B: 226, A: uint8(255 * star.Alpha * pulse)}, true)
	}
	cx, cy := w*.50, h*.42
	vector.FillCircle(screen, cx+10, cy+14, 77, color.NRGBA{R: 1, G: 5, B: 9, A: 145}, true)
	for layer := 8; layer >= 0; layer-- {
		t := float32(layer) / 8
		radius := 46 + t*29
		vector.FillCircle(screen, cx, cy, radius, color.NRGBA{R: uint8(18 + 15*(1-t)), G: uint8(35 + 38*(1-t)), B: uint8(47 + 49*(1-t)), A: uint8(210 - 40*t)}, true)
	}
	for _, crystal := range [][3]float32{{-44, -13, 18}, {39, -20, 16}, {-17, 42, 14}, {30, 34, 12}} {
		vector.FillCircle(screen, cx+crystal[0], cy+crystal[1], crystal[2], color.NRGBA{R: 42, G: 93, B: 105, A: 210}, true)
		vector.StrokeCircle(screen, cx+crystal[0], cy+crystal[1], crystal[2], 1, color.NRGBA{R: 102, G: 224, B: 216, A: 105}, true)
	}
	if a.mining {
		pulse := float32(.65 + .25*math.Sin(time.Since(a.started).Seconds()*5))
		vector.StrokeLine(screen, w*.5, h*.79, cx, cy+55, 3, color.NRGBA{R: 100, G: 240, B: 225, A: uint8(255 * pulse)}, true)
		vector.FillCircle(screen, cx, cy+55, 8, color.NRGBA{R: 140, G: 255, B: 235, A: 200}, true)
	}
	shipX, shipY := w*.5, h*.78
	vector.FillRect(screen, shipX-22, shipY-10, 44, 35, color.NRGBA{R: 25, G: 46, B: 58, A: 255}, true)
	vector.FillCircle(screen, shipX, shipY-8, 18, color.NRGBA{R: 37, G: 68, B: 80, A: 255}, true)
	vector.FillRect(screen, shipX-6, shipY+24, 12, 22, color.NRGBA{R: 74, G: 203, B: 197, A: 120}, true)
	for index := 0; index < 30; index++ {
		t := float32(index) / 30
		alpha := uint8(3 + 22*t*t)
		vector.StrokeRect(screen, float32(index)*5, float32(index)*3, w-float32(index)*10, h-float32(index)*6, 8, color.NRGBA{A: alpha}, true)
	}
}

func capturePNG(screen *ebiten.Image, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return png.Encode(file, screen)
}

func ParseVariant(value string) string {
	if number, err := strconv.Atoi(value); err == nil {
		return []string{"variant-a", "variant-b", "variant-c"}[max(0, min(2, number-1))]
	}
	if len(value) == 1 {
		return "variant-" + value
	}
	return value
}

func fract(value float32) float32 { return value - float32(math.Floor(float64(value))) }
