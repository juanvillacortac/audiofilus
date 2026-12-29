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

// TestFNShortcutWithApp comprueba que el atajo de FN no actúa con la interfaz
// abierta y despierta (su triple FN cambia de modo y su Select es suyo), y
// sí en un juego o en el sleep de la app.
func TestFNShortcutWithApp(t *testing.T) {
	for _, c := range []struct{ open, sleeping, want bool }{
		{false, false, true}, // un juego o la app cerrada
		{true, true, true},   // el sleep de la app
		{true, false, false}, // la interfaz en pantalla
	} {
		if got := fnShortcutOn(c.open, c.sleeping); got != c.want {
			t.Errorf("open=%v sleeping=%v: got %v, want %v", c.open, c.sleeping, got, c.want)
		}
	}
}
