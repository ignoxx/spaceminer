package assets

import "testing"

func TestEveryRepresentativeCueHasLogicalAssetPath(t *testing.T) {
	if len(Cues()) != 6 {
		t.Fatalf("cue count = %d", len(Cues()))
	}
	for _, cue := range Cues() {
		if path, ok := CuePath(cue); !ok || path == "" {
			t.Fatalf("cue %q path = %q, %v", cue, path, ok)
		}
	}
}
