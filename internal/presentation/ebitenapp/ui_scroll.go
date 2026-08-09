package ebitenapp

// scrollState is the small retained state needed by the immediate-mode UI's
// clipped lists. Content and viewport sizes are refreshed by the owner every
// frame; the offset is clamped here so resized panels can never expose rows
// outside their boundary.
type scrollState struct {
	offset         float32
	contentHeight  float32
	viewportHeight float32
}

func (s *scrollState) Set(contentHeight, viewportHeight float32) {
	s.contentHeight = max(0, contentHeight)
	s.viewportHeight = max(0, viewportHeight)
	s.offset = min(max(0, s.offset), s.maxOffset())
}

func (s *scrollState) Scroll(delta float32) {
	s.offset = min(max(0, s.offset+delta), s.maxOffset())
}

func (s *scrollState) Page(direction float32) {
	s.Scroll(direction * max(1, s.viewportHeight*.82))
}

func (s scrollState) maxOffset() float32 {
	return max(0, s.contentHeight-s.viewportHeight)
}

func (s scrollState) Offset() float32 { return s.offset }

func (s scrollState) NeedsScroll() bool {
	return s.maxOffset() > 0
}
