package networkprofile

import (
	"reflect"
	"testing"
	"time"
)

func TestNamedProfilesCoverRequiredConditions(t *testing.T) {
	want := []string{"clean_local", "distant_broadband", "good_broadband", "temporary_outage", "unstable_mobile"}
	if got := Names(); !reflect.DeepEqual(got, want) {
		t.Fatalf("names = %v, want %v", got, want)
	}
	for _, name := range want {
		profile, err := Lookup(name)
		if err != nil || profile.Name != name {
			t.Fatalf("lookup %q = %+v, %v", name, profile, err)
		}
	}
	unstable, _ := Lookup("unstable_mobile")
	if unstable.Delay == 0 || unstable.Jitter == 0 || unstable.LossPercent == 0 || unstable.RateKbit == 0 {
		t.Fatalf("unstable profile does not exercise every continuous impairment: %+v", unstable)
	}
	outage, _ := Lookup("temporary_outage")
	if outage.OutageAfter == 0 || outage.OutageDuration == 0 {
		t.Fatalf("outage profile = %+v", outage)
	}
}

func TestNetemArgsAreStableAndIndividuallyEscaped(t *testing.T) {
	profile := Profile{Delay: 15 * time.Millisecond, Jitter: 3 * time.Millisecond, DelayCorrelationPercent: 25, LossPercent: .1, RateKbit: 50_000}
	want := []string{"delay", "15ms", "3ms", "25%", "distribution", "normal", "loss", "random", "0.1%", "rate", "50000kbit"}
	if got := profile.NetemArgs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("args = %v, want %v", got, want)
	}
}

func TestUnknownProfileIsActionable(t *testing.T) {
	if _, err := Lookup("satellite"); err == nil {
		t.Fatal("unknown profile was accepted")
	}
}
