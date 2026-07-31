package presentation

import (
	"reflect"
	"testing"

	"github.com/ignoxx/spaceminer/internal/assets"
	"github.com/ignoxx/spaceminer/internal/session"
)

func TestPlaceholderSceneIsDeterministic(t *testing.T) {
	first := NewPlaceholderScene(ShowcaseMode)
	second := NewPlaceholderScene(ShowcaseMode)
	if !reflect.DeepEqual(first, second) {
		t.Fatal("placeholder fixture changed between identical constructions")
	}
	if len(first.Stars) == 0 || len(first.Placeholders) == 0 {
		t.Fatal("placeholder fixture must contain visible content")
	}
}

func TestContentSceneKeepsMissingAuthoredVisualVisibleAsPlaceholder(t *testing.T) {
	content := session.PublicContent{Ships: []session.ShipDefinition{{Name: "Prospector", Visual: "ships/missing.png"}}, AsteroidFamilies: []session.AsteroidFamilyDefinition{{Name: "Crystal", Visual: "asteroids/missing.png"}}}
	scene := NewContentScene(ShowcaseMode, content)
	if len(scene.Placeholders) != 2 || scene.Placeholders[0].Asset != "ships/missing.png" || scene.Placeholders[0].Label != "Prospector" {
		t.Fatalf("content scene = %+v", scene.Placeholders)
	}
	want := []string{"ships/missing.png", "asteroids/missing.png"}
	if got := ContentAssetReferences(content); !reflect.DeepEqual(got, want) {
		t.Fatalf("asset references = %v, want %v", got, want)
	}
}

func TestRequiredAssetsAreUniqueAndStable(t *testing.T) {
	scene := NewPlaceholderScene(ShowcaseMode)
	want := []string{"images/ships/starter.png", "images/asteroids/asteroid_1.png", "images/asteroids/asteroid_2.png", "images/asteroids/asteroid_021.png", "images/asteroids/asteroid_022.png", "images/asteroids/asteroid_023.png", "images/asteroids/asteroid_024.png", "images/asteroids/asteroid_025.png", "images/asteroids/asteroid_026.png", "images/asteroids/asteroid_030.png", "images/asteroids/asteroid_031.png", "images/asteroids/asteroid_032.png", "shaders/showcase.kage", "audio/mining.ogg", "audio/discovery.ogg", "audio/cargo_full.ogg", "audio/achievement.ogg", "audio/selling.ogg", "audio/ship_selection.ogg"}
	if got := scene.RequiredAssets(); !reflect.DeepEqual(got, want) {
		t.Fatalf("RequiredAssets() = %v, want %v", got, want)
	}
}

func TestConnectedSceneContainsNoFixtureObjects(t *testing.T) {
	scene := NewConnectedScene()
	if scene.Mode != "" || len(scene.Stars) != 0 || len(scene.Placeholders) != 0 {
		t.Fatalf("connected scene contains fixture presentation: %+v", scene)
	}
}

func TestShowcaseFixtureCloneDoesNotMutateSceneInput(t *testing.T) {
	scene := NewPlaceholderScene(ShowcaseMode)
	clone := scene.Showcase.Clone()
	clone.SelectedShip = 1
	clone.Ships[0].Label = "changed"
	if scene.Showcase.SelectedShip != 0 || scene.Showcase.Ships[0].Label == "changed" {
		t.Fatal("runtime showcase selection mutated immutable scene input")
	}
}

func TestShowcaseFixtureCoversArtistSelectionStates(t *testing.T) {
	fixture := NewShowcaseFixture()
	if len(fixture.Ships) < 1 || len(fixture.Asteroids) < 2 || !fixture.Mining {
		t.Fatalf("incomplete showcase fixture: %+v", fixture)
	}
	static, orbital := false, false
	for _, asteroid := range fixture.Asteroids {
		static = static || !asteroid.Orbital
		orbital = orbital || asteroid.Orbital
	}
	if !static || !orbital {
		t.Fatalf("asteroid motion fixtures static=%v orbital=%v", static, orbital)
	}
	if fixture.Cue != assets.CueMining || fixture.UIState == "" || fixture.Shader == "" {
		t.Fatalf("presentation fixture defaults = %+v", fixture)
	}
}
