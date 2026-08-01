package assets

// Cue is a presentation-only feedback sound. Gameplay code emits facts; the
// client and showcase decide which cue represents them.
type Cue string

const (
	CueMining        Cue = "mining"
	CueDiscovery     Cue = "discovery"
	CueCargoFull     Cue = "cargo_full"
	CueAchievement   Cue = "achievement"
	CueSelling       Cue = "selling"
	CueShipSelection Cue = "ship_selection"
)

var cuePaths = map[Cue]string{
	CueMining:        "audio/mining.ogg",
	CueDiscovery:     "audio/discovery.ogg",
	CueCargoFull:     "audio/cargo_full.ogg",
	CueAchievement:   "audio/achievement.ogg",
	CueSelling:       "audio/selling.ogg",
	CueShipSelection: "audio/ship_selection.ogg",
}

// Ambient is a looping environment bed. It is intentionally separate from
// Cue so an interaction sound never replaces the current world atmosphere.
type Ambient string

const (
	AmbientStation Ambient = "station"
	AmbientSafe    Ambient = "safe"
	AmbientDeep    Ambient = "deep"
)

var ambientPaths = map[Ambient]string{
	AmbientStation: "audio/ambient_station.ogg",
	AmbientSafe:    "audio/ambient_safe.ogg",
	AmbientDeep:    "audio/ambient_deep.ogg",
}

func CuePath(cue Cue) (string, bool) {
	path, ok := cuePaths[cue]
	return path, ok
}

func Cues() []Cue {
	return []Cue{CueMining, CueDiscovery, CueCargoFull, CueAchievement, CueSelling, CueShipSelection}
}

func AmbientPath(ambient Ambient) (string, bool) {
	path, ok := ambientPaths[ambient]
	return path, ok
}

func Ambients() []Ambient {
	return []Ambient{AmbientStation, AmbientSafe, AmbientDeep}
}
