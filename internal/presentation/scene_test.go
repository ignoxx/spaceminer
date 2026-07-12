package presentation

import (
	"reflect"
	"testing"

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
	want := []string{"images/ships/starter.png", "images/asteroids/foundation.png"}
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
