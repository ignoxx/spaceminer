// Package networkprofile defines reproducible Linux network-conditioning inputs.
package networkprofile

import (
	"fmt"
	"sort"
	"strconv"
	"time"
)

// Profile describes one direction of a symmetric conditioned link. Delay is
// one-way; a profile applied to both veth devices produces approximately twice
// that value as base RTT.
type Profile struct {
	Name                    string        `json:"name"`
	Delay                   time.Duration `json:"delay"`
	Jitter                  time.Duration `json:"jitter"`
	DelayCorrelationPercent float64       `json:"delay_correlation_percent"`
	LossPercent             float64       `json:"loss_percent"`
	RateKbit                int           `json:"rate_kbit"`
	OutageAfter             time.Duration `json:"outage_after"`
	OutageDuration          time.Duration `json:"outage_duration"`
}

var profiles = map[string]Profile{
	"clean_local": {
		Name: "clean_local",
	},
	"good_broadband": {
		Name: "good_broadband", Delay: 15 * time.Millisecond, Jitter: 3 * time.Millisecond,
		DelayCorrelationPercent: 25, LossPercent: .1, RateKbit: 50_000,
	},
	"distant_broadband": {
		Name: "distant_broadband", Delay: 75 * time.Millisecond, Jitter: 15 * time.Millisecond,
		DelayCorrelationPercent: 25, LossPercent: .5, RateKbit: 15_000,
	},
	"unstable_mobile": {
		Name: "unstable_mobile", Delay: 110 * time.Millisecond, Jitter: 45 * time.Millisecond,
		DelayCorrelationPercent: 35, LossPercent: 2.5, RateKbit: 4_000,
	},
	"temporary_outage": {
		Name: "temporary_outage", Delay: 35 * time.Millisecond, Jitter: 10 * time.Millisecond,
		DelayCorrelationPercent: 25, LossPercent: .5, RateKbit: 10_000,
		OutageAfter: 12 * time.Second, OutageDuration: 5 * time.Second,
	},
}

func Names() []string {
	names := make([]string, 0, len(profiles))
	for name := range profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func Lookup(name string) (Profile, error) {
	profile, ok := profiles[name]
	if !ok {
		return Profile{}, fmt.Errorf("unknown network profile %q (choose one of %v)", name, Names())
	}
	return profile, nil
}

// NetemArgs returns individual tc-netem arguments. Callers must pass them as
// an argument vector rather than evaluating shell text.
func (p Profile) NetemArgs() []string {
	var args []string
	if p.Delay > 0 {
		args = append(args, "delay", durationMillis(p.Delay))
		if p.Jitter > 0 {
			args = append(args, durationMillis(p.Jitter), percent(p.DelayCorrelationPercent), "distribution", "normal")
		}
	}
	if p.LossPercent > 0 {
		args = append(args, "loss", "random", percent(p.LossPercent))
	}
	if p.RateKbit > 0 {
		args = append(args, "rate", strconv.Itoa(p.RateKbit)+"kbit")
	}
	return args
}

func durationMillis(value time.Duration) string {
	return strconv.FormatInt(value.Milliseconds(), 10) + "ms"
}

func percent(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64) + "%"
}
