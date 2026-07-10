package presentation

import (
	"reflect"
	"testing"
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

func TestRequiredAssetsAreUniqueAndStable(t *testing.T) {
	scene := NewPlaceholderScene(ClientMode)
	want := []string{"images/ships/starter.png", "images/asteroids/foundation.png"}
	if got := scene.RequiredAssets(); !reflect.DeepEqual(got, want) {
		t.Fatalf("RequiredAssets() = %v, want %v", got, want)
	}
}
