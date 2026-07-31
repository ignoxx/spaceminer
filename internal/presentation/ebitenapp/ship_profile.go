package ebitenapp

// shipPresentationProfile gives the provisional ships distinct visual weight
// while they share the starter silhouette. These values are presentation-only:
// authored gameplay statistics remain the source of truth for ship behaviour.
type shipPresentationProfile struct {
	worldSize float32
	uniforms  map[string]float32
}

func shipProfile(shipID string) shipPresentationProfile {
	switch shipID {
	case "prototype_scout":
		return shipPresentationProfile{
			worldSize: 142,
			uniforms: map[string]float32{
				"MainHueNew":      .56,
				"MainBrightNew":   .20,
				"MainValNew":      .46,
				"SecondHueNew":    .60,
				"SecondBrightNew": .34,
				"SecondValNew":    .42,
				"ThirdHueNew":     .50,
				"ThirdBrightNew":  .46,
				"ThirdValNew":     .68,
				"LightHueNew":     .52,
				"RimStrength":     .34,
				"RimColorR":       .28,
				"RimColorG":       .88,
				"RimColorB":       1.00,
				"GlowStrength":    .46,
			},
		}
	case "prototype_hauler":
		return shipPresentationProfile{
			worldSize: 190,
			uniforms: map[string]float32{
				"MainHueNew":      .105,
				"MainBrightNew":   .25,
				"MainValNew":      .42,
				"SecondHueNew":    .51,
				"SecondBrightNew": .19,
				"SecondValNew":    .24,
				"ThirdHueNew":     .085,
				"ThirdBrightNew":  .16,
				"ThirdValNew":     .72,
				"LightHueNew":     .47,
				"RimStrength":     .30,
				"RimColorR":       .24,
				"RimColorG":       .78,
				"RimColorB":       .75,
				"ShadowDarkness":  .68,
			},
		}
	case "prototype_deep_miner":
		return shipPresentationProfile{
			worldSize: 174,
			uniforms: map[string]float32{
				"MainHueNew":      .71,
				"MainBrightNew":   .20,
				"MainValNew":      .36,
				"SecondHueNew":    .055,
				"SecondBrightNew": .30,
				"SecondValNew":    .43,
				"ThirdHueNew":     .86,
				"ThirdBrightNew":  .34,
				"ThirdValNew":     .61,
				"LightHueNew":     .075,
				"RimStrength":     .38,
				"RimColorR":       .96,
				"RimColorG":       .48,
				"RimColorB":       .22,
				"GlowStrength":    .50,
				"ShadowDarkness":  .66,
			},
		}
	default:
		// Starter and unknown provisional definitions retain the established
		// starter presentation exactly.
		return shipPresentationProfile{worldSize: 160}
	}
}

func shipWorldSize(shipID string) float32 {
	return shipProfile(shipID).worldSize
}

func shipPreviewSize(base float32, shipID string) float32 {
	return base * shipWorldSize(shipID) / shipWorldSize("starter")
}

func shipUniforms(shipID string) map[string]any {
	uniforms := defaultShipUniforms()
	for name, value := range shipProfile(shipID).uniforms {
		uniforms[name] = value
	}
	return uniforms
}
