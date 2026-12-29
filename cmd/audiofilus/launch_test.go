package main

import (
	"strings"
	"testing"
)

// TestKnulliEnv comprueba que el juego no hereda las PM_* de Audiofilus
// (con PM_FUNCS_VERSION puesta, funcs.txt no define sus funciones) y que
// el resto del entorno sigue.
func TestKnulliEnv(t *testing.T) {
	t.Setenv("PM_FUNCS_VERSION", "3")
	t.Setenv("PM_PORTNAME", "Audiofilus")
	t.Setenv("AUDIOFILUS_X", "1")
	t.Setenv("PATH", "/usr/bin:/bin")
	var path bool
	for _, kv := range knulliEnv() {
		k, v, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "PM_") || strings.HasPrefix(k, "AUDIOFILUS_") {
			t.Errorf("leaked %s", kv)
		}
		if k == "PATH" && v == "/usr/bin:/bin" {
			path = true
		}
	}
	if !path {
		t.Error("PATH missing")
	}
}
