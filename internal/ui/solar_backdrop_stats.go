package ui

// solarBackdropStats separates background work from foreground rebuilds.
// An upload submission records newly populated pixels used by a draw, not measured driver residency.
type solarBackdropStats struct {
	frameRequests, surfaceRenders, loads, reusedSlots   uint64
	earthShades, earthSurfaceRenders, uploadSubmissions uint64
	bodyDraws, visible, loaded                          [len(solarObjects)]uint64
	peakTextureSlots, peakPendingSlots                  int
}

// noteTextureSlots counts each reusable texture or pending reservation exactly once.
func (s *solarBackdropStats) noteTextureSlots(textures [len(solarObjects)]solarTexture) {
	var slots, pending int
	for _, item := range textures {
		if item.busy || item.bitmap != nil {
			slots++
		}
		if item.busy {
			pending++
		}
	}
	s.peakTextureSlots = max(s.peakTextureSlots, slots)
	s.peakPendingSlots = max(s.peakPendingSlots, pending)
}
