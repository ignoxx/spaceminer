package uiprototype

type category struct {
	name     string
	examples []string
}

var categories = []category{
	{"Foundations", []string{"Typography", "Theme tokens", "Spacing scale", "Icon placeholders", "Dividers", "Interaction states"}},
	{"Buttons & selection", []string{"Buttons", "Icon buttons", "Toggle", "Checkbox", "Radio group", "Segmented control"}},
	{"Values & adjustment", []string{"Progress bars", "Status meters", "Sliders", "Steppers", "Capacity bar", "Loading indicator"}},
	{"Navigation", []string{"Tabs", "Side navigation", "Breadcrumbs", "Pagination", "Back and close", "Shortcut hints"}},
	{"Containers & lists", []string{"Panels", "Cards", "List rows", "Scroll container", "Collapsible section", "Comparison rows"}},
	{"Inputs & overlays", []string{"Text field", "Chat input", "Tooltip", "Popover", "Modal", "Notifications"}},
	{"World & HUD", []string{"HUD meter", "World action", "Target marker", "Destination chip", "Legacy radar", "Transient gain"}},
}

type preset struct {
	name                          string
	hull, energy, radiation       float64
	cargo, cargoCapacity, credits int
}

var presets = []preset{
	{"Normal", 0.82, 0.61, 0.18, 18, 24, 18420},
	{"Empty", 1, 1, 0, 0, 24, 18420},
	{"Full", 0.76, 0.34, 0.42, 24, 24, 18420},
	{"Danger", 0.14, 0.11, 0.91, 22, 24, 18420},
	{"Stress", 0.22, 0.08, 0.86, 24, 24, 18420},
}
