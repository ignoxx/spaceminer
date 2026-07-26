package ebitenapp

import (
	"image"
	_ "image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

func TestAsteroidVariantSelectionIsStableAndUsesBothSprites(t *testing.T) {
	seen := map[string]bool{}
	for _, id := range []string{"alpha", "beta", "gamma", "delta", "epsilon", "zeta"} {
		first := asteroidVisualFor(id, "images/asteroids/asteroid_1.png")
		second := asteroidVisualFor(id, "images/asteroids/asteroid_1.png")
		if first != second {
			t.Fatalf("%s variant changed: %q != %q", id, first, second)
		}
		seen[first] = true
	}
	for _, logicalPath := range asteroidAssetVariants {
		if !seen[logicalPath] {
			t.Fatalf("fixture IDs never selected %q: %v", logicalPath, seen)
		}
	}
}

func TestAsteroidAssetsHaveTransparentPaddingAndMatchingNormalDimensions(t *testing.T) {
	root := filepath.Join("..", "..", "..", "assets")
	for _, logicalPath := range asteroidAssetVariants {
		base := decodeTestImage(t, filepath.Join(root, filepath.FromSlash(logicalPath)))
		normal := decodeTestImage(t, filepath.Join(root, filepath.FromSlash(normalMapPath(logicalPath))))
		if base.Bounds() != normal.Bounds() {
			t.Fatalf("%s bounds %v do not match normal map %v", logicalPath, base.Bounds(), normal.Bounds())
		}
		assertTransparentImageBorder(t, logicalPath, base)
		assertTransparentImageBorder(t, normalMapPath(logicalPath), normal)
	}
}

func decodeTestImage(t *testing.T, path string) image.Image {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	decoded, _, err := image.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	return decoded
}

func assertTransparentImageBorder(t *testing.T, label string, img image.Image) {
	t.Helper()
	bounds := img.Bounds()
	for x := bounds.Min.X; x < bounds.Max.X; x++ {
		for _, y := range []int{bounds.Min.Y, bounds.Max.Y - 1} {
			if _, _, _, alpha := img.At(x, y).RGBA(); alpha != 0 {
				t.Fatalf("%s has alpha %d at border pixel %d,%d", label, alpha, x, y)
			}
		}
	}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for _, x := range []int{bounds.Min.X, bounds.Max.X - 1} {
			if _, _, _, alpha := img.At(x, y).RGBA(); alpha != 0 {
				t.Fatalf("%s has alpha %d at border pixel %d,%d", label, alpha, x, y)
			}
		}
	}
}

func TestAsteroidDisplaySizeTracksMaterialCapacity(t *testing.T) {
	var previous float32
	for _, hp := range []uint32{24, 40, 70, 120} {
		state := &spaceminerpb.AsteroidState{AsteroidId: "same-jitter", MaxHp: hp}
		size := asteroidDisplaySize(state)
		if size <= previous {
			t.Fatalf("hp %d size %.1f did not exceed %.1f", hp, size, previous)
		}
		if size < 64 || size > 210 {
			t.Fatalf("hp %d size %.1f outside presentation bounds", hp, size)
		}
		previous = size
	}
}

func TestAsteroidIdleFloatIsStableBoundedAndPresentationOnly(t *testing.T) {
	state := &spaceminerpb.AsteroidState{AsteroidId: "float-me"}
	x, y := asteroidFloatOffset(state, 12.5, false)
	x2, y2 := asteroidFloatOffset(state, 12.5, false)
	if x != x2 || y != y2 || x == 0 && y == 0 {
		t.Fatalf("idle float is not stable and visible: %.2f %.2f / %.2f %.2f", x, y, x2, y2)
	}
	if x < -5 || x > 5 || y < -5 || y > 5 {
		t.Fatalf("idle float escaped subtle bounds: %.2f %.2f", x, y)
	}
	if rx, ry := asteroidFloatOffset(state, 12.5, true); rx != 0 || ry != 0 {
		t.Fatalf("reduced effects retained idle float: %.2f %.2f", rx, ry)
	}
	state.Orbit = &spaceminerpb.OrbitParameters{}
	if ox, oy := asteroidFloatOffset(state, 12.5, false); ox != 0 || oy != 0 {
		t.Fatalf("moving orbital asteroid also received idle float: %.2f %.2f", ox, oy)
	}
}

func TestAsteroidFamilyPalettesAreDistinctAndStable(t *testing.T) {
	seen := map[asteroidPalette]string{}
	for _, family := range []string{"foundation", "crystal", "ember", "iron"} {
		first := asteroidPaletteFor(family, family+"_biome")
		second := asteroidPaletteFor(family, family+"_biome")
		if !reflect.DeepEqual(first, second) {
			t.Fatalf("%s palette changed: %+v != %+v", family, first, second)
		}
		if other := seen[first]; other != "" {
			t.Fatalf("%s and %s share palette %+v", family, other, first)
		}
		seen[first] = family
	}
}

func TestDecorativeBeltStonesAreStableSmallAndPresentationOnly(t *testing.T) {
	state := &spaceminerpb.AsteroidState{
		AsteroidId: "asteroid:42", FieldId: "field:7", FamilyId: "foundation", MaxHp: 70,
	}
	first, firstCount := decorativeBeltStones(state)
	second, secondCount := decorativeBeltStones(state)
	if firstCount < 18 || secondCount < 18 {
		t.Fatal("asteroid with a field did not create belt stones")
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("belt stones changed: %+v != %+v", first, second)
	}
	seenFar, seenNear := false, false
	for _, stone := range first[:firstCount] {
		if stone.size > 76 || stone.size < 7 {
			t.Fatalf("decorative stone size %.1f is outside the authored belt range", stone.size)
		}
		if stone.offsetX == 0 && stone.offsetY == 0 {
			t.Fatal("decorative stone overlaps mineable asteroid")
		}
		seenFar = seenFar || stone.depth < 1
		seenNear = seenNear || stone.depth > 1
		if stone.kind != beltStoneSprite {
			t.Fatalf("decorative body is a primitive rather than an asteroid sprite: %+v", stone)
		}
	}
	if !seenFar || !seenNear {
		t.Fatalf("stones do not span depth bands: %+v", first[:firstCount])
	}
	if got, count := decorativeBeltStones(&spaceminerpb.AsteroidState{AsteroidId: "no-field"}); count != 0 {
		t.Fatalf("asteroid without an authoritative field created belt stones: %+v", got)
	}
}

func TestDecorativeBeltStoneLayoutDoesNotAllocatePerFrame(t *testing.T) {
	state := &spaceminerpb.AsteroidState{AsteroidId: "asteroid:42", FieldId: "field:7", MaxHp: 70}
	var stones [30]beltStone
	allocations := testing.AllocsPerRun(1000, func() {
		stones, _ = decorativeBeltStones(state)
	})
	if allocations != 0 {
		t.Fatalf("decorative belt layout allocates %.1f times per asteroid per frame: %+v", allocations, stones)
	}
}

func TestAsteroidDamageChipsTrackDamagePersistAndResetOnRespawn(t *testing.T) {
	state := &spaceminerpb.AsteroidState{AsteroidId: "chip-rock", MaxHp: 100, RemainingHp: 90}
	first, firstCount := asteroidDamageChips(state)
	if firstCount == 0 {
		t.Fatal("damaged asteroid produced no persistent chips")
	}
	second, secondCount := asteroidDamageChips(state)
	if !reflect.DeepEqual(first, second) || firstCount != secondCount {
		t.Fatal("damage chips are not deterministic")
	}
	state.RemainingHp = 25
	_, damagedCount := asteroidDamageChips(state)
	if damagedCount <= firstCount {
		t.Fatalf("chip count did not grow with damage: %d -> %d", firstCount, damagedCount)
	}
	state.RemainingHp = state.MaxHp
	if _, count := asteroidDamageChips(state); count != 0 {
		t.Fatalf("respawned asteroid retained %d chips", count)
	}
}

func TestDepletedAsteroidStudsAreVariedStableAndOnlyForZeroHP(t *testing.T) {
	state := &spaceminerpb.AsteroidState{AsteroidId: "husk-rock", MaxHp: 100, RemainingHp: 0}
	first, count := depletedAsteroidStuds(state)
	second, secondCount := depletedAsteroidStuds(state)
	if count < 8 || count > 12 || count != secondCount || !reflect.DeepEqual(first, second) {
		t.Fatalf("invalid deterministic stud count=%d/%d first=%+v second=%+v", count, secondCount, first, second)
	}
	sizes := map[float32]bool{}
	for _, fragment := range first[:count] {
		if fragment.kind != beltStoneSprite || fragment.offsetX == 0 && fragment.offsetY == 0 {
			t.Fatalf("depletion stud is not an offset asteroid sprite: %+v", fragment)
		}
		sizes[fragment.size] = true
	}
	if len(sizes) < 2 {
		t.Fatalf("depletion studs do not vary in size: %+v", first[:count])
	}
	state.RemainingHp = 1
	if _, count := depletedAsteroidStuds(state); count != 0 {
		t.Fatalf("live asteroid produced %d depletion studs", count)
	}
}

func TestAsteroidAssetReferencesCoverBasesNormalsAndShader(t *testing.T) {
	got := AsteroidAssetReferences()
	want := []string{
		"images/asteroids/asteroid_1.png", "images/asteroids/asteroid_1_n.png",
		"images/asteroids/asteroid_2.png", "images/asteroids/asteroid_2_n.png",
		AsteroidShaderPath,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("asset references = %v, want %v", got, want)
	}
}
