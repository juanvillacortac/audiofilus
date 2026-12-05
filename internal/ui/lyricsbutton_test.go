package ui

import "testing"

// En Now Playing, Y del mando (ActPause y ActLyrics a la vez) abre y cierra
// la letra sin pausar; Espacio (solo ActPause) sigue pausando. En otra
// pantalla, Y pausa como siempre.
func TestYOpensLyrics(t *testing.T) {
	a := &App{offline: true, w: 320, h: 240, screen: NowPlaying}
	a.playingSong.Path = "a.mp3"
	toggles := 0
	sendHook = func(cmd string, args []string) {
		if cmd == "toggle" {
			toggles++
		}
	}
	defer func() { sendHook = nil }()
	push := func(acts ...Action) {
		a.input = Input{}
		for _, act := range acts {
			a.input.inject(act)
		}
		a.updateMain()
	}

	push(ActPause, ActLyrics) // Y
	if !a.lyricsOn || toggles != 0 {
		t.Fatalf("Y: lyrics %v, %d pauses; want lyrics open and no pause", a.lyricsOn, toggles)
	}
	push(ActPause, ActLyrics)
	if a.lyricsOn || toggles != 0 {
		t.Fatalf("Y again: lyrics %v, %d pauses; want lyrics closed and no pause", a.lyricsOn, toggles)
	}
	push(ActPause) // Espacio
	if a.lyricsOn || toggles != 1 {
		t.Fatalf("Space: lyrics %v, %d pauses; want a pause", a.lyricsOn, toggles)
	}

	a.screen = LibraryScreen
	push(ActPause, ActLyrics)
	if a.lyricsOn || toggles != 2 {
		t.Errorf("Y in the library: lyrics %v, %d pauses; want a pause", a.lyricsOn, toggles)
	}
}
