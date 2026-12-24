package route

// reached packs the predecessor plus one into the low 24 bits, and the search round into the high eight.
// maxSquares*headings is 16,000,000, so every state's predecessor plus one fits. Zero means no predecessor.
// Distances stay in a separate cost slice, without narrowing their range.
type reached uint32

const (
	predecessorBits         = 24
	predecessorMask reached = 1<<predecessorBits - 1
	roundStep       reached = 1 << predecessorBits
)

func (r reached) from() state { return state(r&predecessorMask) - 1 }

func (r *router) nextRound() {
	r.round += roundStep
	if r.round == 0 {
		// Clear generations before reusing the first one. Stale distances need no clearing: improve
		// consults them only when the state's generation matches the current nonzero round.
		clear(r.reached)
		r.round = roundStep
	}
}
