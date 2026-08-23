package session

import "testing"

func TestPublicContentCloneOwnsShipVariationUniforms(t *testing.T) {
	original := PublicContent{
		Ships: []ShipDefinition{{VisualVariations: []ShipVisualVariation{{
			ID: "factory", ShaderUniforms: map[string]float64{"MainHueNew": .6},
		}}}},
		Biomes: []BiomeDefinition{{AsteroidTemplates: []AsteroidTemplateWeight{{TemplateID: "small", Weight: 1}}}},
	}
	cloned := original.Clone()
	cloned.Ships[0].VisualVariations[0].ShaderUniforms["MainHueNew"] = .2
	cloned.Biomes[0].AsteroidTemplates[0].Weight = 2
	if got := original.Ships[0].VisualVariations[0].ShaderUniforms["MainHueNew"]; got != .6 {
		t.Fatalf("clone mutated original shader uniforms: %g", got)
	}
	if got := original.Biomes[0].AsteroidTemplates[0].Weight; got != 1 {
		t.Fatalf("clone mutated original biome template weights: %g", got)
	}
}
