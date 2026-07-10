// Package presentation defines renderer-neutral, client-safe scene data.
package presentation

const (
	ClientMode   = "CLIENT PLACEHOLDER"
	ShowcaseMode = "OFFLINE SHOWCASE"
)

// Point is a position on the fixed logical presentation canvas.
type Point struct {
	X float32
	Y float32
}

// PlaceholderObject describes a visible fallback for unfinished authored art.
type PlaceholderObject struct {
	Label string
	Asset string
	At    Point
	Size  float32
}

// Scene is immutable renderer input after it is handed to a presentation loop.
type Scene struct {
	Mode         string
	Stars        []Point
	Placeholders []PlaceholderObject
}

// NewPlaceholderScene returns a deterministic fixture for client and showcase.
func NewPlaceholderScene(mode string) Scene {
	stars := make([]Point, 96)
	for i := range stars {
		stars[i] = Point{
			X: float32((i*397 + 113) % 2560),
			Y: float32((i*i*53 + i*97 + 41) % 1440),
		}
	}

	return Scene{
		Mode:  mode,
		Stars: stars,
		Placeholders: []PlaceholderObject{
			{Label: "STARTER SHIP", Asset: "images/ships/starter.png", At: Point{X: 1310, Y: 760}, Size: 96},
			{Label: "ASTEROID FAMILY", Asset: "images/asteroids/foundation.png", At: Point{X: 1770, Y: 590}, Size: 150},
			{Label: "ASTEROID FAMILY", Asset: "images/asteroids/foundation.png", At: Point{X: 1970, Y: 930}, Size: 112},
		},
	}
}

// RequiredAssets returns unique fixture paths in stable order.
func (s Scene) RequiredAssets() []string {
	seen := make(map[string]struct{}, len(s.Placeholders))
	paths := make([]string, 0, len(s.Placeholders))
	for _, object := range s.Placeholders {
		if _, exists := seen[object.Asset]; exists {
			continue
		}
		seen[object.Asset] = struct{}{}
		paths = append(paths, object.Asset)
	}
	return paths
}
