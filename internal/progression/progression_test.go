package progression

import (
	"github.com/ignoxx/spaceminer/internal/content"
	"github.com/ignoxx/spaceminer/internal/persistence"
	"testing"
)

func TestDiscoveriesAchievementsTitlesAndSelection(t *testing.T) {
	a := persistence.Account{Discoveries: map[string]struct{}{}, Ships: map[string]persistence.Ship{"starter": {Usable: true}}}
	if !RecordDiscovery(&a, "ferrite") || RecordDiscovery(&a, "ferrite") {
		t.Fatal("discovery was not idempotent")
	}
	defs := []content.Achievement{{ID: "collector", Condition: "discoveries", Threshold: 1, Title: "Prospector"}, {ID: "pilot", Condition: "ships_collected", Threshold: 1}}
	if got := Evaluate(&a, defs); len(got) != 2 {
		t.Fatalf("grants=%v", got)
	}
	if got := Evaluate(&a, defs); len(got) != 0 {
		t.Fatalf("duplicate grants=%v", got)
	}
	if a.SelectedTitle != "Prospector" {
		t.Fatalf("title=%q", a.SelectedTitle)
	}
	if a.LatestAchievementID != "pilot" {
		t.Fatalf("latest achievement=%q", a.LatestAchievementID)
	}
	if err := SelectShip(&a, "missing"); !errorsIs(err, ErrNotOwned) {
		t.Fatalf("selection error=%v", err)
	}
	if err := SelectShip(&a, "starter"); err != nil {
		t.Fatal(err)
	}
	if err := SelectTitle(&a, "Unknown"); !errorsIs(err, ErrTitleNotOwned) {
		t.Fatalf("unknown title error=%v", err)
	}
	if err := SelectTitle(&a, "Prospector"); err != nil || a.SelectedTitle != "Prospector" {
		t.Fatalf("title selection error=%v selected=%q", err, a.SelectedTitle)
	}
	if err := SelectTitle(&a, ""); err != nil || a.SelectedTitle != "" {
		t.Fatalf("title clearing error=%v selected=%q", err, a.SelectedTitle)
	}
}
func TestUnlockProfilesAndDeterministicNearbyLeaderboard(t *testing.T) {
	a := persistence.Account{AccountID: "b", LifetimeScore: 10, Achievements: map[string]struct{}{"earned": {}}, Ships: map[string]persistence.Ship{"starter": {Usable: true}}, Discoveries: map[string]struct{}{"x": {}}, Statistics: persistence.Statistics{FurthestPoint: 20, LargestCargoHaul: 7}}
	if !Unlocked(a, content.Ship{RequiredAchievementID: "earned"}) || Unlocked(a, content.Ship{RequiredAchievementID: "other"}) {
		t.Fatal("unlock eligibility wrong")
	}
	p := PublicProfile(a, "Bee", "")
	ranks := Leaderboard(LifetimeScore, []LeaderboardEntry{{AccountID: "c", Profile: Profile{LifetimeScore: 10}}, {AccountID: "b", Profile: p}, {AccountID: "a", Profile: Profile{LifetimeScore: 10}}})
	if ranks[0].AccountID != "a" || ranks[1].AccountID != "b" {
		t.Fatalf("ties=%v", ranks)
	}
	if got := Nearby(ranks, "b", 1); len(got) != 3 {
		t.Fatalf("nearby=%v", got)
	}
	hauls := Leaderboard(LargestCargoHaul, []LeaderboardEntry{{AccountID: "c", Profile: Profile{LargestCargoHaul: 9}}, {AccountID: "b", Profile: p}, {AccountID: "a", Profile: Profile{LargestCargoHaul: 9}}})
	if hauls[0].AccountID != "a" || hauls[1].AccountID != "c" || hauls[2].Value != 7 {
		t.Fatalf("largest haul ranks=%v", hauls)
	}
}
func errorsIs(got, want error) bool { return got == want }
