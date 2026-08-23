package content

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadValidatesCompleteContentAndKeepsSecretsPrivate(t *testing.T) {
	root, assets := writeFixture(t, "starter")
	snapshot, err := Load(root, assets)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	public := snapshot.Public()
	if public.Version == "" || public.CompatibilityVersion != 3 || len(public.Ships) != 1 {
		t.Fatalf("unexpected public snapshot: %+v", public)
	}
	if public.World.StationID != "central" || public.World.SafeZoneRadius != 100 {
		t.Fatalf("authoritative station facts = %+v", public.World)
	}
	table, ok := snapshot.LootTable("foundation")
	if !ok || table.Entries[0].Weight != 7 {
		t.Fatalf("hidden table = %+v, %v", table, ok)
	}
	public.Ships[0].Name = "mutated"
	if snapshot.Public().Ships[0].Name == "mutated" {
		t.Fatal("public accessor exposed mutable snapshot state")
	}
	encoded, err := json.Marshal(snapshot.Public())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "LootTable") || strings.Contains(string(encoded), "ResourceID") {
		t.Fatalf("public snapshot exposed hidden loot fields: %s", encoded)
	}
	if len(snapshot.Warnings()) == 0 || !strings.Contains(snapshot.Warnings()[0], "explicit placeholder") {
		t.Fatalf("missing visual warnings = %v", snapshot.Warnings())
	}
	serverPath := filepath.Join(root, "server/loot_tables/foundation.toml")
	secret, err := os.ReadFile(serverPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(serverPath, []byte(strings.Replace(string(secret), "weight = 7", "weight = 9", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(root, assets)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Public().Version != snapshot.Public().Version {
		t.Fatal("server-only probability changed public revision")
	}
	if reloaded.Version() == snapshot.Version() {
		t.Fatal("server-only edit did not change complete snapshot version")
	}
}

func TestSessionContentOwnsShipVariationUniforms(t *testing.T) {
	root, assets := writeFixture(t, "starter")
	snapshot, err := Load(root, assets)
	if err != nil {
		t.Fatal(err)
	}
	mapped := snapshot.SessionContent()
	if got := mapped.Ships[0].DefaultVisualVariationID; got != "factory" {
		t.Fatalf("default variation = %q", got)
	}
	mapped.Ships[0].VisualVariations[0].ShaderUniforms["MainHueNew"] = .1
	if got := snapshot.Public().Ships[0].VisualVariations[0].ShaderUniforms["MainHueNew"]; got != .6 {
		t.Fatal("session mapping exposed authored shader uniform map")
	}
}

func TestLoadReturnsActionableValidationErrors(t *testing.T) {
	root, assets := writeFixture(t, "BAD ID")
	_, err := Load(root, assets)
	if err == nil || !strings.Contains(err.Error(), `ship id "BAD ID"`) || !strings.Contains(err.Error(), "must match") {
		t.Fatalf("Load() error = %v", err)
	}
}

func TestLoadRejectsUnknownBiomeTemplateOverride(t *testing.T) {
	root, assets := writeFixture(t, "starter")
	path := filepath.Join(root, "public/biomes/safe.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, []byte("\n[[asteroid_template]]\ntemplate_id = \"missing\"\nweight = 1\n")...)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = Load(root, assets)
	if err == nil || !strings.Contains(err.Error(), `known template_id`) {
		t.Fatalf("Load() error = %v", err)
	}
}

func TestLoadRejectsUnknownShipPaletteUniform(t *testing.T) {
	root, assets := writeFixture(t, "starter")
	path := filepath.Join(root, "public/ships/starter.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.Replace(string(data), `MainHueNew = 0.6`, `Throttle = 1`, 1))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = Load(root, assets)
	if err == nil || !strings.Contains(err.Error(), `runtime-only shader uniform "Throttle"`) {
		t.Fatalf("Load() error = %v", err)
	}
}

func TestLoadRejectsIncompleteOrbitalAsteroid(t *testing.T) {
	root, assets := writeFixture(t, "starter")
	path := filepath.Join(root, "public/asteroids/foundation.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.Replace(string(data), "family_id = \"foundation\"", "family_id = \"foundation\"\nmotion = \"orbital\"", 1))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = Load(root, assets)
	if err == nil || !strings.Contains(err.Error(), "requires positive semi_major_axis") {
		t.Fatalf("Load() error = %v", err)
	}
}

func TestLoadRejectsImpossibleAsteroidFieldGeneration(t *testing.T) {
	root, assets := writeFixture(t, "starter")
	path := filepath.Join(root, "public/world/universe.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.Replace(string(data), "max_asteroids = 4", "max_asteroids = 100", 1))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = Load(root, assets)
	if err == nil || !strings.Contains(err.Error(), "cannot fit within the placement margin") {
		t.Fatalf("Load() error = %v", err)
	}
}

func TestLoadRejectsInvalidAsteroidBeltConstraints(t *testing.T) {
	root, assets := writeFixture(t, "starter")
	path := filepath.Join(root, "public/world/universe.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, []byte("belt_asteroid_ratio = 0.75\nbelt_length_ratio = 0.7\nbelt_thickness_ratio = 0.8\n")...)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = Load(root, assets)
	if err == nil || !strings.Contains(err.Error(), "belt_thickness_ratio") {
		t.Fatalf("Load() error = %v", err)
	}
}

func TestLoadRejectsGeneratedFamilyWithoutHiddenLootTable(t *testing.T) {
	root, assets := writeFixture(t, "starter")
	familyPath := filepath.Join(root, "public/asteroid_families/empty.toml")
	if err := os.WriteFile(familyPath, []byte("id = \"empty\"\nname = \"Empty\"\nvisual = \"asteroids/empty.png\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	biomePath := filepath.Join(root, "public/biomes/safe.toml")
	data, err := os.ReadFile(biomePath)
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.Replace(string(data), "family_id = \"foundation\"", "family_id = \"empty\"", 1))
	if err := os.WriteFile(biomePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = Load(root, assets)
	if err == nil || !strings.Contains(err.Error(), `generated asteroid family "empty" has no hidden loot table`) {
		t.Fatalf("Load() error = %v", err)
	}
}

func TestActivatorReplacesOnlyAtBoundaryAndRejectsIncompatibleContent(t *testing.T) {
	initial := fixtureSnapshot("one", 3)
	activator, err := NewActivator(initial, 3)
	if err != nil {
		t.Fatal(err)
	}
	next := fixtureSnapshot("two", 3)
	if err := activator.Propose(next); err != nil {
		t.Fatal(err)
	}
	if activator.Active().Version() != "one" {
		t.Fatal("proposal activated before tick boundary")
	}
	if active, changed := activator.ActivatePending(); !changed || active.Version() != "two" {
		t.Fatalf("activation = %q, %v", active.Version(), changed)
	}
	if err := activator.Propose(fixtureSnapshot("three", 4)); err == nil {
		t.Fatal("incompatible proposal accepted")
	}
	if active, changed := activator.ActivatePending(); changed || active.Version() != "two" {
		t.Fatal("incompatible proposal replaced active content")
	}
}

func TestWatchDebouncesAndRejectsInvalidCompleteEdit(t *testing.T) {
	root, assets := writeFixture(t, "starter")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events, err := Watch(ctx, root, assets, 30*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	shipPath := filepath.Join(root, "public/ships/starter.toml")
	data, _ := os.ReadFile(shipPath)
	if err := os.WriteFile(shipPath, []byte(strings.Replace(string(data), `name = "Starter"`, `name = "Edited"`, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case event := <-events:
		if event.Err != nil || event.Snapshot.Public().Ships[0].Name != "Edited" {
			t.Fatalf("valid event = %+v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for debounced snapshot")
	}
	if err := os.WriteFile(shipPath, []byte("id = ["), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case event := <-events:
		if event.Err == nil || event.Snapshot != nil {
			t.Fatalf("invalid event = %+v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for rejected edit")
	}
}

func fixtureSnapshot(version string, compatibility uint64) *Snapshot {
	return newSnapshot(Public{Version: version, CompatibilityVersion: compatibility}, map[string]LootTable{}, nil)
}

func writeFixture(t *testing.T, shipID string) (string, string) {
	t.Helper()
	root, assets := t.TempDir(), t.TempDir()
	files := map[string]string{
		"public/content.toml":                      "compatibility_version = 3\n",
		"public/ships/starter.toml":                "id = \"" + shipID + "\"\nname = \"Starter\"\ndescription = \"Balanced\"\nrole = \"generalist\"\nvisual = \"ships/starter.png\"\ndefault_visual_variation_id = \"factory\"\nspeed = 1\ncargo_capacity = 1\nbattery_capacity = 1\nmax_hull = 1\nhull_repair_seconds = 5\nenergy_regeneration = 1\nmining_speed = 1\nmining_energy_per_second = 1\nmining_range = 1\ndrill_strength = 1\nradiation_resistance = 0\ninsurance_mode = \"unlimited\"\nrecovery_hull_percent = 0.1\nrecovery_energy_percent = 0.1\n[[visual_variation]]\nid = \"factory\"\nname = \"Factory\"\nshader_uniforms = { MainHueNew = 0.6 }\n",
		"public/biomes/safe.toml":                  "id = \"safe\"\nname = \"Safe\"\nbackground = \"biomes/safe.png\"\nexploration_significance = \"First expeditions\"\nradiation = 0\nmin_distance = 0\nmax_distance = 1000\ndirection_degrees = 0\narc_degrees = 360\n[[asteroid_family]]\nfamily_id = \"foundation\"\nweight = 1\n",
		"public/world/universe.toml":               "id = \"shared-universe\"\nstation_id = \"central\"\nstation_name = \"Central\"\nstation_visual = \"stations/central.png\"\nsafe_zone_radius = 100\n[asteroid_field_generation]\nmin_asteroids = 2\nmax_asteroids = 4\nplacement_margin_ratio = 0.1\nminimum_separation_ratio = 0.2\nstatic_weight = 1\norbital_weight = 0\n",
		"public/asteroid_families/foundation.toml": "id = \"foundation\"\nname = \"Foundation\"\nvisual = \"asteroids/foundation.png\"\n",
		"public/asteroids/foundation.toml":         "id = \"foundation-static\"\nfamily_id = \"foundation\"\ngeneration_weight = 1\nmax_hp = 10\nresistance = 1\nrespawn_seconds = 5\n",
		"public/resources/ferrite.toml":            "id = \"ferrite\"\nname = \"Ferrite\"\nicon = \"resources/ferrite.png\"\ncredit_value = 1\n",
		"public/achievements/first.toml":           "id = \"first\"\nname = \"First\"\ndescription = \"First\"\nicon = \"achievements/first.png\"\ncondition = \"discoveries\"\nthreshold = 1\n",
		"server/loot_tables/foundation.toml":       "id = \"foundation\"\nasteroid_family_id = \"foundation\"\n[[entry]]\nresource_id = \"ferrite\"\nweight = 7\n",
	}
	for path, value := range files {
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root, assets
}
