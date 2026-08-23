package simulation

import (
	"fmt"
	"sort"
)

const (
	// These are owner-calibrated comfort floors from direct play on 2026-08-14.
	// They are not derived from credits/minute and must not be silently traded
	// away for economic efficiency.
	MinimumComfortableShipSpeed   = 120.0
	MinimumComfortableMiningRange = 250.0

	// The connected client uses one screen pixel per game unit at its default
	// 1280x720 window. This reference converts authored values into an
	// understandable static-world crossing time; it does not simulate parallax,
	// animation, sound, or other presentation.
	ExperienceViewportWidthGU  = 1280.0
	ExperienceViewportHeightGU = 720.0
)

type ExperienceAudit struct {
	Calibration                 string                `json:"calibration"`
	MinimumComfortableSpeed     float64               `json:"minimum_comfortable_speed"`
	MinimumComfortableRange     float64               `json:"minimum_comfortable_mining_range"`
	ReferenceViewportWidthGU    float64               `json:"reference_viewport_width_gu"`
	ReferenceViewportHeightGU   float64               `json:"reference_viewport_height_gu"`
	PresentationMotionSimulated bool                  `json:"presentation_motion_simulated"`
	AutomaticTargetApproach     bool                  `json:"automatic_target_approach"`
	HumanApproachInputSimulated bool                  `json:"human_approach_input_simulated"`
	Ships                       []ShipExperienceAudit `json:"ships"`
	Warnings                    []string              `json:"warnings,omitempty"`
}

type ShipExperienceAudit struct {
	ShipID                         string  `json:"ship_id"`
	Speed                          float64 `json:"speed"`
	SpeedBand                      string  `json:"speed_band"`
	BelowComfortableSpeed          bool    `json:"below_comfortable_speed"`
	SecondsPer1000GU               float64 `json:"seconds_per_1000_gu"`
	ReferenceScreenCrossingSeconds float64 `json:"reference_screen_crossing_seconds"`
	MiningRange                    float64 `json:"mining_range"`
	RangeBand                      string  `json:"range_band"`
	BelowComfortableRange          bool    `json:"below_comfortable_range"`
	RangeShareOfScreenHeight       float64 `json:"range_share_of_reference_screen_height"`
}

func (e *Engine) ExperienceAudit() ExperienceAudit {
	report := ExperienceAudit{
		Calibration:                 "owner playtest: below 120 feels too slow; 120 is the starting floor; 175 feels advanced; 210 feels good; 250 feels endgame-fast; mining range should never be below 250 GU",
		MinimumComfortableSpeed:     MinimumComfortableShipSpeed,
		MinimumComfortableRange:     MinimumComfortableMiningRange,
		ReferenceViewportWidthGU:    ExperienceViewportWidthGU,
		ReferenceViewportHeightGU:   ExperienceViewportHeightGU,
		PresentationMotionSimulated: false,
		AutomaticTargetApproach:     true,
		HumanApproachInputSimulated: false,
	}
	shipIDs := make([]string, 0, len(e.ships))
	for id := range e.ships {
		shipIDs = append(shipIDs, id)
	}
	sort.Strings(shipIDs)
	for _, id := range shipIDs {
		ship := e.ships[id]
		value := ShipExperienceAudit{
			ShipID: id, Speed: ship.Speed, SpeedBand: speedExperienceBand(ship.Speed),
			BelowComfortableSpeed:          ship.Speed < MinimumComfortableShipSpeed,
			SecondsPer1000GU:               1000 / ship.Speed,
			ReferenceScreenCrossingSeconds: ExperienceViewportWidthGU / ship.Speed,
			MiningRange:                    ship.MiningRange, RangeBand: rangeExperienceBand(ship.MiningRange),
			BelowComfortableRange:    ship.MiningRange < MinimumComfortableMiningRange,
			RangeShareOfScreenHeight: ship.MiningRange / ExperienceViewportHeightGU,
		}
		if value.BelowComfortableSpeed {
			report.Warnings = append(report.Warnings, fmt.Sprintf("%s speed %.0f is below the owner-calibrated %.0f floor", id, ship.Speed, MinimumComfortableShipSpeed))
		}
		if value.BelowComfortableRange {
			report.Warnings = append(report.Warnings, fmt.Sprintf("%s mining range %.0f is below the owner-calibrated %.0f GU floor", id, ship.MiningRange, MinimumComfortableMiningRange))
		}
		report.Ships = append(report.Ships, value)
	}
	return report
}

func speedExperienceBand(speed float64) string {
	switch {
	case speed < MinimumComfortableShipSpeed:
		return "below_playtest_floor"
	case speed < 175:
		return "baseline"
	case speed < 210:
		return "advanced"
	case speed < 250:
		return "fast"
	default:
		return "endgame_fast"
	}
}

func rangeExperienceBand(miningRange float64) string {
	switch {
	case miningRange < MinimumComfortableMiningRange:
		return "below_playtest_floor"
	case miningRange < 300:
		return "baseline"
	case miningRange < 350:
		return "comfortable"
	default:
		return "long_range"
	}
}
