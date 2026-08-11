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
	inputEvidence := flag.String("input-evidence", "", "deterministic selected text-field value for visual evidence")
	auditEvidence := flag.String("audit-evidence", "", "deterministic component interaction state for visual review")
	flag.Parse()

	ebiten.SetWindowTitle("Spaceminer · UI Prototype")
	ebiten.SetWindowSize(*width, *height)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	app := uiprototype.New(*width, *height, *category, *preset)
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
