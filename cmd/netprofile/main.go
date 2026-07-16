package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/ignoxx/spaceminer/internal/networkprofile"
)

func main() {
	name := flag.String("name", "clean_local", "named network profile")
	format := flag.String("format", "json", "output format: json, tc-args, outage-after-seconds, or outage-duration-seconds")
	flag.Parse()
	profile, err := networkprofile.Lookup(*name)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	switch *format {
	case "json":
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		err = encoder.Encode(struct {
			Name                    string  `json:"name"`
			OneWayDelayMillis       float64 `json:"one_way_delay_millis"`
			JitterMillis            float64 `json:"jitter_millis"`
			DelayCorrelationPercent float64 `json:"delay_correlation_percent"`
			LossPercent             float64 `json:"loss_percent"`
			RateKbit                int     `json:"rate_kbit"`
			OutageAfterSeconds      float64 `json:"outage_after_seconds"`
			OutageDurationSeconds   float64 `json:"outage_duration_seconds"`
		}{
			Name: profile.Name, OneWayDelayMillis: float64(profile.Delay.Milliseconds()), JitterMillis: float64(profile.Jitter.Milliseconds()),
			DelayCorrelationPercent: profile.DelayCorrelationPercent, LossPercent: profile.LossPercent, RateKbit: profile.RateKbit,
			OutageAfterSeconds: profile.OutageAfter.Seconds(), OutageDurationSeconds: profile.OutageDuration.Seconds(),
		})
	case "tc-args":
		for _, arg := range profile.NetemArgs() {
			fmt.Println(arg)
		}
	case "outage-after-seconds":
		fmt.Printf("%.3f\n", profile.OutageAfter.Seconds())
	case "outage-duration-seconds":
		fmt.Printf("%.3f\n", profile.OutageDuration.Seconds())
	default:
		err = fmt.Errorf("unknown format %q", *format)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}
