package ebitenapp

import (
	"reflect"
	"testing"
)

func TestStarterShipProfilePreservesEstablishedPresentation(t *testing.T) {
	if got := shipWorldSize("starter"); got != 160 {
		t.Fatalf("starter world size = %v, want 160", got)
	}
	if got, want := shipUniforms("starter"), defaultShipUniforms(); !reflect.DeepEqual(got, want) {
		t.Fatalf("starter uniforms changed:\n got: %#v\nwant: %#v", got, want)
	}
}

func TestProvisionalShipProfilesCommunicateTheirRoles(t *testing.T) {
	scout := shipWorldSize("prototype_scout")
	starter := shipWorldSize("starter")
	deepMiner := shipWorldSize("prototype_deep_miner")
	hauler := shipWorldSize("prototype_hauler")
	if !(scout < starter && starter < deepMiner && deepMiner < hauler) {
		t.Fatalf("ship visual weights do not read scout < starter < deep miner < hauler: %v, %v, %v, %v", scout, starter, deepMiner, hauler)
	}

	starterUniforms := shipUniforms("starter")
	for _, id := range []string{"prototype_scout", "prototype_hauler", "prototype_deep_miner"} {
		if reflect.DeepEqual(shipUniforms(id), starterUniforms) {
			t.Errorf("provisional ship %q did not receive a distinct palette", id)
		}
	}
}

func TestUnknownShipProfileFallsBackToStarter(t *testing.T) {
	if got := shipWorldSize("future-authored-ship"); got != shipWorldSize("starter") {
		t.Fatalf("unknown ship world size = %v, want starter fallback", got)
	}
	if got, want := shipUniforms("future-authored-ship"), shipUniforms("starter"); !reflect.DeepEqual(got, want) {
		t.Fatalf("unknown ship palette does not use starter fallback:\n got: %#v\nwant: %#v", got, want)
	}
}

func TestShipPreviewSizePreservesRoleScale(t *testing.T) {
	const base = float32(100)
	if got := shipPreviewSize(base, "starter"); got != base {
		t.Fatalf("starter preview size = %v, want %v", got, base)
	}
	if got := shipPreviewSize(base, "prototype_scout"); got >= base {
		t.Fatalf("scout preview size = %v, want lighter than starter", got)
	}
	if got := shipPreviewSize(base, "prototype_hauler"); got <= base {
		t.Fatalf("hauler preview size = %v, want heavier than starter", got)
	}
}
