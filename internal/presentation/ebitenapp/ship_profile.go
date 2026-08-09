package ebitenapp

import "github.com/ignoxx/spaceminer/internal/session"

// Ship silhouettes already carry most of their relative scale in their
// authored sprite sheets. These modest presentation sizes preserve that
// hierarchy without making the compact starter unreadably small.
func shipWorldSize(shipID string) float32 {
	switch shipID {
	case "prototype_scout":
		return 180
	case "prototype_hauler":
		return 192
	case "prototype_deep_miner":
		return 196
	case "horizon_survey":
		return 174
	case "ion_runner":
		return 164
	case "freight_mule":
		return 210
	case "citadel_barge":
		return 228
	case "ember_cutter":
		return 202
	case "void_lance":
		return 216
	default:
		return 188
	}
}

func shipPreviewSize(base float32, shipID string) float32 {
	return base * shipWorldSize(shipID) / shipWorldSize("starter")
}

func visualVariation(ship session.ShipDefinition, requestedID string) (session.ShipVisualVariation, bool) {
	wanted := requestedID
	if wanted == "" {
		wanted = ship.DefaultVisualVariationID
	}
	for _, variation := range ship.VisualVariations {
		if variation.ID == wanted {
			return variation, true
		}
	}
	if len(ship.VisualVariations) > 0 {
		return ship.VisualVariations[0], true
	}
	return session.ShipVisualVariation{}, false
}

// shipUniforms layers authored palette overrides over the shader's stable
// technical defaults. The TOML content, not a renderer switch statement, owns
// every named visual variation.
func shipUniforms(ship session.ShipDefinition, variationID string) map[string]any {
	uniforms := defaultShipUniforms()
	variation, ok := visualVariation(ship, variationID)
	if !ok {
		return uniforms
	}
	for name, value := range variation.ShaderUniforms {
		uniforms[name] = float32(value)
	}
	return uniforms
}
