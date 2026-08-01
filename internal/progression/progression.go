// Package progression evaluates authored permanent progression and produces
// privacy-safe social projections. Callers retain ownership of Account state.
package progression

import (
	"errors"
	"sort"

	"github.com/ignoxx/spaceminer/internal/content"
	"github.com/ignoxx/spaceminer/internal/persistence"
)

var ErrLocked = errors.New("ship is locked")
var ErrNotOwned = errors.New("ship is not owned")
var ErrTitleNotOwned = errors.New("title is not unlocked")

func RecordDiscovery(a *persistence.Account, resourceID string) bool {
	if a.Discoveries == nil {
		a.Discoveries = map[string]struct{}{}
	}
	if _, exists := a.Discoveries[resourceID]; exists {
		return false
	}
	a.Discoveries[resourceID] = struct{}{}
	return true
}

// AchievementValue returns the authoritative account value for an authored
// achievement condition. Keeping this mapping in progression prevents the
// server and transport projections from silently drifting apart.
func AchievementValue(a persistence.Account, condition string) uint64 {
	switch condition {
	case "discoveries":
		return uint64(len(a.Discoveries))
	case "expeditions":
		return a.Statistics.Expeditions
	case "credits_earned":
		return a.Statistics.CreditsEarned
	case "ships_collected":
		return uint64(len(a.Ships))
	case "deaths":
		return a.Statistics.Deaths
	case "furthest_expedition":
		return uint64(a.Statistics.FurthestPoint)
	case "largest_cargo_haul":
		return a.Statistics.LargestCargoHaul
	default:
		return 0
	}
}

// Evaluate grants every currently satisfied achievement and its authored title.
// Repeated or overlapping triggers are harmless because both sets are keyed.
func Evaluate(a *persistence.Account, definitions []content.Achievement) []string {
	if a.Achievements == nil {
		a.Achievements = map[string]struct{}{}
	}
	if a.Titles == nil {
		a.Titles = map[string]struct{}{}
	}
	granted := []string{}
	for _, d := range definitions {
		if _, ok := a.Achievements[d.ID]; ok {
			continue
		}
		value := AchievementValue(*a, d.Condition)
		if value < d.Threshold {
			continue
		}
		a.Achievements[d.ID] = struct{}{}
		a.LatestAchievementID = d.ID
		granted = append(granted, d.ID)
		if d.Title != "" {
			a.Titles[d.Title] = struct{}{}
			if a.SelectedTitle == "" {
				a.SelectedTitle = d.Title
			}
		}
	}
	sort.Strings(granted)
	return granted
}

func Unlocked(a persistence.Account, ship content.Ship) bool {
	_, ok := a.Achievements[ship.RequiredAchievementID]
	return ship.RequiredAchievementID == "" || ok
}

func SelectShip(a *persistence.Account, shipID string) error {
	s, ok := a.Ships[shipID]
	if !ok || !s.Usable {
		return ErrNotOwned
	}
	a.SelectedShipID = shipID
	return nil
}

// SelectTitle equips an already-earned title. An empty title intentionally
// clears the public distinction so the player can return to an untitled
// presentation without changing permanent progression.
func SelectTitle(a *persistence.Account, title string) error {
	if title != "" {
		if _, ok := a.Titles[title]; !ok {
			return ErrTitleNotOwned
		}
	}
	a.SelectedTitle = title
	return nil
}

type Profile struct {
	DisplayName, CurrentShipID, Title, LatestAchievementID string
	LifetimeScore                                          uint64
	ShipsCollected, DiscoveriesCollected                   uint64
	FurthestExpedition                                     float64
	LargestCargoHaul                                       uint64
}

func PublicProfile(a persistence.Account, displayName, latestAchievement string) Profile {
	if latestAchievement == "" && len(a.Achievements) > 0 {
		latestAchievement = a.LatestAchievementID
		// Accounts created before the chronology field was introduced retain a
		// deterministic fallback until their next achievement is earned.
		if latestAchievement == "" {
			ids := make([]string, 0, len(a.Achievements))
			for id := range a.Achievements {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			latestAchievement = ids[len(ids)-1]
		}
	}
	return Profile{DisplayName: displayName, CurrentShipID: a.SelectedShipID, Title: a.SelectedTitle, LatestAchievementID: latestAchievement, LifetimeScore: a.LifetimeScore, ShipsCollected: uint64(len(a.Ships)), DiscoveriesCollected: uint64(len(a.Discoveries)), FurthestExpedition: a.Statistics.FurthestPoint, LargestCargoHaul: a.Statistics.LargestCargoHaul}
}

type Category string

const (
	LifetimeScore        Category = "lifetime_score"
	ShipsCollected       Category = "ships_collected"
	DiscoveriesCollected Category = "discoveries_collected"
	FurthestExpedition   Category = "furthest_expedition"
	LargestCargoHaul     Category = "largest_cargo_haul"
)

type Rank struct {
	Rank                   uint64
	AccountID, DisplayName string
	Value                  float64
}

type LeaderboardEntry struct {
	AccountID string
	Profile   Profile
}

func Leaderboard(category Category, entries []LeaderboardEntry) []Rank {
	r := make([]Rank, len(entries))
	for i, entry := range entries {
		p := entry.Profile
		v := float64(p.LifetimeScore)
		switch category {
		case ShipsCollected:
			v = float64(p.ShipsCollected)
		case DiscoveriesCollected:
			v = float64(p.DiscoveriesCollected)
		case FurthestExpedition:
			v = p.FurthestExpedition
		case LargestCargoHaul:
			v = float64(p.LargestCargoHaul)
		}
		r[i] = Rank{AccountID: entry.AccountID, DisplayName: p.DisplayName, Value: v}
	}
	sort.Slice(r, func(i, j int) bool {
		if r[i].Value != r[j].Value {
			return r[i].Value > r[j].Value
		}
		return r[i].AccountID < r[j].AccountID
	})
	for i := range r {
		r[i].Rank = uint64(i + 1)
	}
	return r
}
func Nearby(ranks []Rank, accountID string, radius int) []Rank {
	idx := -1
	for i, r := range ranks {
		if r.AccountID == accountID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil
	}
	lo := max(0, idx-radius)
	hi := min(len(ranks), idx+radius+1)
	return append([]Rank(nil), ranks[lo:hi]...)
}
