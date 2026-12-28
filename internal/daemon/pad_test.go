package daemon

import (
	"testing"

	"github.com/juanvillacortac/audiofilus/internal/input"
)

// TestSleepGestureOff comprueba que con los gestos apagados ningún gesto de
// los gatillos hace nada en el sleep, pero Start sigue despertando.
func TestSleepGestureOff(t *testing.T) {
	for _, a := range []input.Action{input.Prev, input.Next, input.SeekBack, input.SeekForward, input.TogglePause, input.Random} {
		if got := sleepGesture(a, true); got != input.NoAction {
			t.Errorf("%v with gestures off: got %v", a, got)
		}
		if got := sleepGesture(a, false); got != a {
			t.Errorf("%v with gestures on: got %v", a, got)
		}
	}
	if got := sleepGesture(input.Wake, true); got != input.Wake {
		t.Errorf("Start with gestures off: got %v, want wake", got)
	}
}
