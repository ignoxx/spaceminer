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

func TestEveryAmbientHasLogicalAssetPath(t *testing.T) {
	if len(Ambients()) != 3 {
		t.Fatalf("ambient count = %d", len(Ambients()))
	}
	for _, ambient := range Ambients() {
		if path, ok := AmbientPath(ambient); !ok || path == "" {
			t.Fatalf("ambient %q path = %q, %v", ambient, path, ok)
		}
	}
}
