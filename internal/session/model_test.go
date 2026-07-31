package session

import "testing"

func TestPublicContentCloneOwnsShipVariationUniforms(t *testing.T) {
	original := PublicContent{Ships: []ShipDefinition{{VisualVariations: []ShipVisualVariation{{
		ID: "factory", ShaderUniforms: map[string]float64{"MainHueNew": .6},
	}}}}}
	cloned := original.Clone()
	cloned.Ships[0].VisualVariations[0].ShaderUniforms["MainHueNew"] = .2
	if got := original.Ships[0].VisualVariations[0].ShaderUniforms["MainHueNew"]; got != .6 {
		t.Fatalf("clone mutated original shader uniforms: %g", got)
	}
}
