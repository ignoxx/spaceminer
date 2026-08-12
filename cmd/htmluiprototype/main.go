// Command htmluiprototype runs the throwaway HTML/CSS-to-Ebitengine UI lab.
package main

import (
	"flag"
	"fmt"
	"log"
	"path/filepath"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/ignoxx/spaceminer/internal/htmluiprototype"
)

func main() {
	width := flag.Int("width", 1600, "initial window width")
	height := flag.Int("height", 900, "initial window height")
	variant := flag.String("variant", "a", "initial design variant: a, b, or c")
	htmlPath := flag.String("html", filepath.FromSlash("internal/htmluiprototype/prototype/expedition.html"), "authored HTML file")
	cssPath := flag.String("css", filepath.FromSlash("internal/htmluiprototype/prototype/expedition.css"), "authored CSS file")
	capture := flag.String("capture", "", "capture a deterministic PNG and exit")
	settings := flag.Bool("settings", false, "open the interactive settings specimen on launch")
	bounds := flag.Bool("bounds", false, "draw every computed layout box")
	flag.Parse()

	app, err := htmluiprototype.NewApp(*htmlPath, *cssPath, *width, *height, htmluiprototype.ParseVariant(*variant), *capture)
	if err != nil {
		log.Fatal(err)
	}
	defer app.Runtime.Close()
	if *settings {
		app.ShowSettings()
	}
	app.Runtime.DebugBounds = *bounds
	ebiten.SetWindowTitle("Spaceminer · HTML/CSS UI Prototype")
	ebiten.SetWindowSize(*width, *height)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	if err := ebiten.RunGame(app); err != nil && err != ebiten.Termination {
		log.Fatal(err)
	}
	fmt.Printf("HTML/CSS prototype: nodes=%d rules=%d reload=%s layout=%s cache-build=%s composite=%s\n", len(app.Runtime.Document.Nodes), len(app.Runtime.Styles.Rules), app.Runtime.ReloadDuration, app.Runtime.LayoutDuration, app.Runtime.CacheBuildDuration, app.Runtime.PaintDuration)
}
