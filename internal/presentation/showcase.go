package presentation

import (
	"slices"

	"github.com/ignoxx/spaceminer/internal/assets"
	"github.com/ignoxx/spaceminer/internal/session"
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
	UIState          string
	Cue              assets.Cue
	Bloom            bool
	Shader           string
	SelectedShip     int
	SelectedAsteroid int
}

func NewShowcaseFixture() *ShowcaseFixture {
	asteroids := make([]FixtureObject, 0, 9)
	for _, number := range []string{"021", "022", "023", "024", "025", "026", "030", "031", "032"} {
		asteroids = append(asteroids, FixtureObject{
			ID: "showcase-asteroid-" + number, Label: "ASTEROID " + number,
			Asset: "images/asteroids/asteroid_" + number + ".png", Kind: "mineable asteroid",
			At: Point{X: 1670, Y: 680}, Size: 176, HP: 20, MaxHP: 20,
		})
	}
	// Keep one motion scenario in the same catalogue so artists can verify
	// that mining, orbiting, core shake, and independent stud drift compose.
	asteroids[1].Orbital = true
	asteroids[1].OrbitX, asteroids[1].OrbitY, asteroids[1].PeriodSec = 190, 90, 8
	return &ShowcaseFixture{
		Ships: []FixtureObject{
			{ID: "starter", Label: "STARTER SHIP", Asset: "images/ships/starter.png", Kind: "ship", At: Point{X: 1280, Y: 790}, Size: 160, HP: 82, MaxHP: 100},
		},
		Asteroids: asteroids,
		Mining:    true, HeroFlying: true, UIState: "EXPEDITION HUD", Cue: assets.CueMining,
		Bloom: true, Shader: "shaders/showcase.kage",
	}
}

// BindShowcaseShips replaces fallback fixtures with the authored public ship
// catalogue. This makes the lab consume the same IDs, names, visuals, and
// presentation profiles as connected play.
func (f *ShowcaseFixture) BindShowcaseShips(ships []session.ShipDefinition) {
	if f == nil || len(ships) == 0 {
		return
	}
	f.Ships = make([]FixtureObject, 0, len(ships))
	for _, ship := range ships {
		f.Ships = append(f.Ships, FixtureObject{
			ID: ship.ID, Label: ship.Name, Asset: ship.Visual, Kind: "ship",
			At: Point{X: 1280, Y: 790}, Size: 160, HP: float32(ship.MaxHull), MaxHP: float32(ship.MaxHull),
		})
	}
	f.SelectedShip = min(f.SelectedShip, len(f.Ships)-1)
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
