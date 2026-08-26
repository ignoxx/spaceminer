// Command uiprototype runs the throwaway, serverless Spaceminer UI design lab.
package main

import (
	"flag"
	"log"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/ignoxx/spaceminer/internal/uiprototype"
)

func main() {
	width := flag.Int("width", 1280, "initial window width")
	height := flag.Int("height", 720, "initial window height")
	category := flag.Int("category", 0, "initial gallery category index")
	preset := flag.Int("preset", 0, "initial state preset index")
	view := flag.String("view", "expedition", "initial view: expedition or gallery")
	scenario := flag.String("scenario", "normal", "expedition scenario: normal, targeted, mining, danger, station-nearby, or docked")
	overlay := flag.String("overlay", "", "open surface: map, settings, station-sell, station-sold, station-hangar, station-profile, or station-ranks")
	clean := flag.Bool("clean", false, "hide prototype-only scenario controls")
	legacyMinimap := flag.Bool("legacy-minimap", false, "show the optional legacy minimap")
	uiScale := flag.Float64("ui-scale", 1, "expedition UI scale (0.8 to 1.25)")
	textScale := flag.Float64("text-scale", 1, "prototype text scale (0.8 to 1.4)")
	inputEvidence := flag.String("input-evidence", "", "deterministic selected text-field value for visual evidence")
	auditEvidence := flag.String("audit-evidence", "", "deterministic component interaction state for visual review")
	flag.Parse()

	ebiten.SetWindowTitle("Spaceminer · UI Prototype")
	ebiten.SetWindowSize(*width, *height)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	app := uiprototype.New(*width, *height, *category, *preset)
	app.SetView(*view)
	if !app.SetExpeditionScenario(*scenario) {
		log.Printf("unknown expedition scenario %q; using normal", *scenario)
		app.SetExpeditionScenario("normal")
	}
	app.SetLabControls(!*clean)
	app.SetPresentationScales(*uiScale, *textScale)
	app.SetLegacyMinimap(*legacyMinimap)
	app.SetExpeditionOverlay(*overlay)
	if *inputEvidence != "" {
		app.SetInputEvidence(*inputEvidence)
	}
	if *auditEvidence != "" {
		app.SetAuditEvidence(*auditEvidence)
	}
	if err := ebiten.RunGame(app); err != nil {
		log.Fatal(err)
	}
}
