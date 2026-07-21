package content

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestAuthoredAsteroidRespawnCooldownIsProvisionalFiveMinutes(t *testing.T) {
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not locate authored content from test source")
	}
	repositoryRoot := filepath.Clean(filepath.Join(filepath.Dir(filename), "..", ".."))
	snapshot, err := Load(filepath.Join(repositoryRoot, "content", "src"), filepath.Join(repositoryRoot, "content", "assets"))
	if err != nil {
		t.Fatalf("load authored content: %v", err)
	}
	want := map[string]bool{"foundation-static": false, "foundation-orbital": false}
	for _, asteroid := range snapshot.Public().Asteroids {
		if _, foundation := want[asteroid.ID]; !foundation {
			continue
		}
		want[asteroid.ID] = true
		if asteroid.RespawnSeconds != 300 {
			t.Errorf("asteroid %q respawn_seconds = %g, want provisional 300", asteroid.ID, asteroid.RespawnSeconds)
		}
	}
	for id, found := range want {
		if !found {
			t.Errorf("foundation asteroid %q was not loaded", id)
		}
	}
}
