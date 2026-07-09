package safety

import (
	"math/rand"
)

// Randomizer governs future viewport, mouse, and velocity randomization.
// Currently defined as placeholders to keep the architecture extensible.
type Randomizer struct{}

type Viewport struct {
	Width  int
	Height int
}

func NewRandomizer() *Randomizer {
	return &Randomizer{}
}

func (r *Randomizer) GetRandomViewport() Viewport {
	widths := []int{1280, 1366, 1440, 1536, 1600, 1920}
	heights := []int{720, 768, 900, 864, 900, 1080}
	idx := rand.Intn(len(widths))
	return Viewport{
		Width:  widths[idx],
		Height: heights[idx],
	}
}

// MouseMoveExpr returns a javascript placeholder expression simulating human-like mouse moves.
func (r *Randomizer) MouseMoveExpr(startX, startY, endX, endY int) string {
	return ""
}
