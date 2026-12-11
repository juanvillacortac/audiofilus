package ui

import (
	"os"
	"path/filepath"
	"testing"
)

// TestYTPlaylistFile comprueba que bajar una lista de YouTube Music no pisa
// una lista tuya que se llame igual, y que bajarla otra vez reescribe la que
// ya se había bajado.
func TestYTPlaylistFile(t *testing.T) {
	dir := t.TempDir()
	mine := filepath.Join(dir, "Chill.m3u8")
	if err := writeM3U(mine, []Song{{Path: "/m/a.mp3"}}, ""); err != nil {
		t.Fatal(err)
	}
	p := ytPlaylistFile(dir, "VLPL1", "Chill")
	if p != filepath.Join(dir, "Chill 2.m3u8") {
		t.Fatalf("first download went to %s", p)
	}
	if err := writeM3U(p, []Song{{Path: "/m/b.mp3"}}, ytListMark("VLPL1")); err != nil {
		t.Fatal(err)
	}
	if again := ytPlaylistFile(dir, "VLPL1", "Chill"); again != p {
		t.Errorf("second download went to %s, want %s", again, p)
	}
	if other := ytPlaylistFile(dir, "VLPL2", "Chill"); other != filepath.Join(dir, "Chill 3.m3u8") {
		t.Errorf("another playlist with the same name went to %s", other)
	}
	if b, _ := os.ReadFile(mine); string(b) != "#EXTM3U\n#EXTINF:-1, - \n/m/a.mp3\n" {
		t.Errorf("your own playlist changed: %q", b)
	}
}
