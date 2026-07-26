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
				"MainHueNew":      .13,
				"MainBrightNew":   .18,
				"MainValNew":      .30,
				"SecondHueNew":    .10,
				"SecondBrightNew": .24,
				"SecondValNew":    .30,
				"ThirdHueNew":     .075,
				"ThirdBrightNew":  .38,
				"ThirdValNew":     .62,
				"LightHueNew":     .12,
				"RimStrength":     .30,
				"RimColorR":       1.00,
				"RimColorG":       .60,
				"RimColorB":       .24,
				"ShadowDarkness":  .68,
			},
		}
	case "prototype_deep_miner":
		return shipPresentationProfile{
			worldSize: 174,
			uniforms: map[string]float32{
				"MainHueNew":      .73,
				"MainBrightNew":   .17,
				"MainValNew":      .40,
				"SecondHueNew":    .67,
				"SecondBrightNew": .27,
				"SecondValNew":    .48,
				"ThirdHueNew":     .84,
				"ThirdBrightNew":  .39,
				"ThirdValNew":     .66,
				"LightHueNew":     .79,
				"RimStrength":     .38,
				"RimColorR":       .68,
				"RimColorG":       .48,
				"RimColorB":       1.00,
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
