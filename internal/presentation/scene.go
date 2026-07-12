// Package presentation defines renderer-neutral, client-safe scene data.
package presentation

import "github.com/ignoxx/spaceminer/internal/session"

const (
	ShowcaseMode = "OFFLINE SHOWCASE"
)

// Point is a position on the fixed logical presentation canvas.
type Point struct {
	X float32
	Y float32
}

// NewConnectedScene creates an empty presentation background. Connected-mode
// world objects are built only from authoritative session events.
func NewConnectedScene() Scene { return Scene{} }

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

// NewContentScene binds authored public visual references to the existing
// explicit placeholder geometry. A missing file therefore stays conspicuous
// instead of making the authored object disappear.
func NewContentScene(mode string, content session.PublicContent) Scene {
	scene := NewPlaceholderScene(mode)
	objects := make([]PlaceholderObject, 0, 1+len(content.AsteroidFamilies))
	if len(content.Ships) > 0 {
		objects = append(objects, PlaceholderObject{Label: content.Ships[0].Name, Asset: content.Ships[0].Visual, At: Point{X: 1310, Y: 760}, Size: 96})
	}
	positions := []Point{{X: 1770, Y: 590}, {X: 1970, Y: 930}}
	for i, family := range content.AsteroidFamilies {
		if i == len(positions) {
			break
		}
		objects = append(objects, PlaceholderObject{Label: family.Name, Asset: family.Visual, At: positions[i], Size: []float32{150, 112}[i]})
	}
	if len(objects) > 0 {
		scene.Placeholders = objects
	}
	return scene
}

func ContentAssetReferences(content session.PublicContent) []string {
	seen := make(map[string]struct{})
	var paths []string
	add := func(path string) {
		if _, exists := seen[path]; path != "" && !exists {
			seen[path] = struct{}{}
			paths = append(paths, path)
		}
	}
	for _, value := range content.Ships {
		add(value.Visual)
	}
	for _, value := range content.Biomes {
		add(value.Background)
	}
	for _, value := range content.AsteroidFamilies {
		add(value.Visual)
	}
	for _, value := range content.Resources {
		add(value.Icon)
	}
	for _, value := range content.Achievements {
		add(value.Icon)
	}
	add(content.World.StationVisual)
	return paths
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
