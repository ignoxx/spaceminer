package ebitenapp

import (
	"reflect"
	"testing"

	"github.com/ignoxx/spaceminer/internal/session"
)

func TestShipUniformsUseAuthoredDefaultAndRequestedVariation(t *testing.T) {
	ship := session.ShipDefinition{
		DefaultVisualVariationID: "workhorse",
		VisualVariations: []session.ShipVisualVariation{
			{ID: "workhorse", ShaderUniforms: map[string]float64{"MainHueNew": .25}},
			{ID: "ember", ShaderUniforms: map[string]float64{"MainHueNew": .75, "GlowStrength": .9}},
		},
	}
	if got := shipUniforms(ship, "")["MainHueNew"]; got != float32(.25) {
		t.Fatalf("default main hue = %v", got)
	}
	if got := shipUniforms(ship, "ember")["MainHueNew"]; got != float32(.75) {
		t.Fatalf("selected main hue = %v", got)
	}
	if got := shipUniforms(ship, "ember")["GlowStrength"]; got != float32(.9) {
		t.Fatalf("selected glow = %v", got)
	}
}

func TestShipUniformsWithoutAuthoredVariationUseTechnicalDefaults(t *testing.T) {
	if got, want := shipUniforms(session.ShipDefinition{}, "missing"), defaultShipUniforms(); !reflect.DeepEqual(got, want) {
		t.Fatalf("fallback uniforms changed:\n got: %#v\nwant: %#v", got, want)
	}
}

func TestShipSilhouetteScaleOrderMatchesAuthoredHullOrder(t *testing.T) {
	if !(shipWorldSize("prototype_scout") < shipWorldSize("starter") &&
		shipWorldSize("starter") < shipWorldSize("prototype_hauler") &&
		shipWorldSize("prototype_hauler") < shipWorldSize("prototype_deep_miner")) {
		t.Fatal("logical ship scales do not preserve scout < starter < hauler < deep miner")
	}
}

func TestShipWorldSizesStayCompactBesideWorldObjects(t *testing.T) {
	want := map[string]float32{
		"prototype_scout":      180,
		"starter":              188,
		"prototype_hauler":     192,
		"prototype_deep_miner": 196,
	}
	for shipID, expected := range want {
		if got := shipWorldSize(shipID); got != expected {
			t.Errorf("shipWorldSize(%q) = %v, want %v", shipID, got, expected)
		}
	}
}

func TestUnknownShipProfileFallsBackToStarterScale(t *testing.T) {
	if got := shipWorldSize("future-authored-ship"); got != shipWorldSize("starter") {
		t.Fatalf("unknown ship world size = %v, want starter fallback", got)
	}
}
