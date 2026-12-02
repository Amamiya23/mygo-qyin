//go:build !js

package mygo

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// A requested save persists updated bounds once they settle, even if the window never closes.
func TestWindowStateSavesOnSettlement(t *testing.T) {
	previousStates, previousStore := windowStates, App.windowStateStore()
	t.Cleanup(func() {
		windowStates = previousStates
		App.SetWindowStateStore(previousStore)
	})
	windowStates.loaded, windowStates.dirty, windowStates.cleared = false, false, false
	store := &settleStateStore{}
	App.SetWindowStateStore(store)

	native := &settleStateWindow{bounds: platform.Rect{X: 100, Y: 200, Width: 760, Height: 120}}
	w := &Window{stateKey: "desktop-lyrics", native: native}
	w.settleState()
	if store.states != nil {
		t.Fatal("capturing settled bounds saved without a request")
	}

	native.bounds.X, native.bounds.Y, native.bounds.Width = 150, 250, 900
	w.stateSavePending = true
	w.settleState()
	want := WindowState{X: 150, Y: 250, Width: 900, Height: 120}
	if got := store.states[w.stateKey]; got != want {
		t.Fatalf("saved state = %+v, want %+v", got, want)
	}

	native.bounds.Height = 140
	w.settleState()
	if got := store.states[w.stateKey]; got != want {
		t.Fatalf("the next unrequested capture overwrote saved state: %+v", got)
	}
}

type settleStateWindow struct {
	platform.Window
	bounds platform.Rect
}

func (w *settleStateWindow) Bounds() platform.Rect { return w.bounds }
func (*settleStateWindow) IsMinimized() bool       { return false }
func (*settleStateWindow) IsMaximized() bool       { return false }
func (*settleStateWindow) IsFullScreen() bool      { return false }

type settleStateStore struct{ states map[string]WindowState }

func (*settleStateStore) LoadWindowStates() (map[string]WindowState, error) { return nil, nil }
func (s *settleStateStore) SaveWindowStates(states map[string]WindowState) error {
	s.states = states
	return nil
}
