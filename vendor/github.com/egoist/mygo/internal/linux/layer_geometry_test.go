//go:build linux && !android && (amd64 || arm64)

package linux

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestLayerFractionalScaleBottomEdge checks that dragging reaches the bottom of a logical output.
func TestLayerFractionalScaleBottomEdge(t *testing.T) {
	logical := gdkRectangle{X: -1707, Y: 20, Width: 1707, Height: 1067}
	panel := platform.Rect{X: -3000, Y: 3000, Width: 760, Height: 151}
	got := clampLayerDrag(panel, logical)
	if got.X != -1707 || got.Y+got.Height != 1087 {
		t.Fatalf("wrong boundary on negative-origin output: %+v", got)
	}
}
