package presentation

import (
	"slices"

	"github.com/ignoxx/spaceminer/internal/assets"
)

// FixtureObject is deterministic, renderer-neutral presentation input used
// only by the offline showcase. Connected scenes never contain these values.
type FixtureObject struct {
	ID        string
	Label     string
	Asset     string
	Kind      string
	At        Point
	Size      float32
	HP        float32
	MaxHP     float32
	Orbital   bool
	OrbitX    float32
	OrbitY    float32
	PeriodSec float64
}

type ShowcaseFixture struct {
	Ships            []FixtureObject
	Asteroids        []FixtureObject
	Mining           bool
	HeroFlying       bool
	CrowdSize        int
	UIState          string
	Cue              assets.Cue
	Bloom            bool
	Shader           string
	SelectedShip     int
	SelectedAsteroid int
}

func NewShowcaseFixture() *ShowcaseFixture {
	return &ShowcaseFixture{
		Ships: []FixtureObject{
			{ID: "starter", Label: "STARTER SHIP", Asset: "images/ships/starter.png", Kind: "ship", At: Point{X: 1280, Y: 790}, Size: 240, HP: 82, MaxHP: 100},
			{ID: "missing-ship", Label: "MISSING SHIP", Asset: "images/ships/missing-showcase.png", Kind: "ship", At: Point{X: 1280, Y: 790}, Size: 88, HP: 35, MaxHP: 100},
		},
		Asteroids: []FixtureObject{
			{ID: "static-foundation", Label: "STATIC ASTEROID", Asset: "images/asteroids/asteroid_1.png", Kind: "asteroid", At: Point{X: 1670, Y: 680}, Size: 138, HP: 12, MaxHP: 20},
			{ID: "orbital-crystal", Label: "ORBITAL ASTEROID", Asset: "images/asteroids/asteroid_2.png", Kind: "asteroid", At: Point{X: 1650, Y: 730}, Size: 124, HP: 5, MaxHP: 20, Orbital: true, OrbitX: 190, OrbitY: 90, PeriodSec: 8},
		},
		Mining: true, HeroFlying: true, CrowdSize: 8, UIState: "EXPEDITION HUD", Cue: assets.CueMining,
		Bloom: true, Shader: "shaders/showcase.kage",
	}
}

func (f *ShowcaseFixture) Clone() *ShowcaseFixture {
	if f == nil {
		return nil
	}
	clone := *f
	clone.Ships = slices.Clone(f.Ships)
	clone.Asteroids = slices.Clone(f.Asteroids)
	return &clone
}

func (s Scene) IsShowcase() bool { return s.Showcase != nil }

func (s Scene) RequiredAssets() []string {
	seen := make(map[string]struct{}, len(s.Placeholders))
	paths := make([]string, 0, len(s.Placeholders))
	add := func(path string) {
		if path == "" {
			return
		}
		if _, exists := seen[path]; exists {
			return
		}
		seen[path] = struct{}{}
		paths = append(paths, path)
	}
	for _, object := range s.Placeholders {
		add(object.Asset)
	}
	if s.Showcase != nil {
		for _, object := range s.Showcase.Ships {
			add(object.Asset)
		}
		for _, object := range s.Showcase.Asteroids {
			add(object.Asset)
		}
		add(s.Showcase.Shader)
		for _, cue := range assets.Cues() {
			path, _ := assets.CuePath(cue)
			add(path)
		}
	}
	return paths
}
