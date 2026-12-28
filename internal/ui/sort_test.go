package ui

import (
	"testing"

	"github.com/juanvillacortac/audiofilus/internal/config"
)

// TestLibSort comprueba los órdenes de la biblioteca: por año y por fecha
// van de lo más nuevo a lo más viejo, por título sin importar mayúsculas ni
// acentos, el de siempre no cambia nada, y la vista no salta por letras si
// el orden no es alfabético.
func TestLibSort(t *testing.T) {
	songs := []Song{
		{Path: "/m/a.mp3", Title: "Zebra", Artist: "A", Album: "Old"},
		{Path: "/m/b.mp3", Title: "árbol", Artist: "B", Album: "New"},
		{Path: "/m/c.mp3", Title: "Mango", Artist: "C", Album: "Mid"},
	}
	lib := &Library{Songs: songs, meta: map[string]songMeta{
		"/m/a.mp3": {year: 1990, added: 300},
		"/m/b.mp3": {year: 2020, added: 100},
		"/m/c.mp3": {year: 2005, added: 200},
	}}
	for _, s := range songs {
		lib.Albums = append(lib.Albums, &Album{Title: s.Album, Artist: s.Artist, Songs: []Song{s}})
	}
	a := &App{lib: lib, local: lib}
	a.cfg.UI = config.UI{}
	titles := func(ss []Song) (out []string) {
		for _, s := range ss {
			out = append(out, s.Title)
		}
		return out
	}
	albums := func(als []*Album) (out []string) {
		for _, al := range als {
			out = append(out, al.Title)
		}
		return out
	}
	check := func(name string, got []string, want ...string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s: got %v, want %v", name, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s: got %v, want %v", name, got, want)
				return
			}
		}
	}
	check("songs by title", titles(a.sortSongs(songs, "title")), "árbol", "Mango", "Zebra")
	check("songs recently added", titles(a.sortSongs(songs, "added")), "Zebra", "Mango", "árbol")
	check("songs default", titles(a.sortSongs(songs, "")), "Zebra", "árbol", "Mango")
	check("albums by year", albums(a.sortAlbums(lib.Albums, "year")), "New", "Mid", "Old")
	check("lib untouched", albums(lib.Albums), "Old", "New", "Mid")

	a.cfg.UI.LibSort = map[string]string{"albums": "year", "songs": "bogus"}
	if v := a.rootView(tabAlbums); v.letterKey(0, false) != "" {
		t.Errorf("albums by year still jump by letter: %q", v.letterKey(0, false))
	}
	if v := a.rootView(tabSongs); v.sort != "" {
		t.Errorf("unknown saved sort %q was used", v.sort)
	}
}
