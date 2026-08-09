package ebitenapp

import "testing"

func TestAsteroidGlowColorKeepsFamilyAndBiomeIdentity(t *testing.T) {
	crystal := [3]float32{}
	crystal[0], crystal[1], crystal[2] = asteroidGlowColor("crystal", "crystal_reach")
	ember := [3]float32{}
	ember[0], ember[1], ember[2] = asteroidGlowColor("ember", "ember_expanse")
	if crystal == ember {
		t.Fatalf("crystal and ember glow colors collapsed to the same value: %v", crystal)
	}
	for name, color := range map[string][3]float32{"crystal": crystal, "ember": ember} {
		for channel, value := range color {
			if value < 0 || value > 1 {
				t.Fatalf("%s glow channel %d escaped normalized range: %.3f", name, channel, value)
			}
		}
	}
}
