package ui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juanvillacortac/audiofilus/internal/lyrics"
)

// TestLyricsBatch comprueba el lote de letras: encuentra la que falta, se
// salta la que tiene su .lrc sin preguntar a internet, no vuelve a preguntar
// por una que ya se resolvió, espera mientras la pantalla está apagada y
// escribe choices.json una sola vez al final.
func TestLyricsBatch(t *testing.T) {
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if r.URL.Query().Get("track_name") == "Found" {
			_ = json.NewEncoder(w).Encode([]lyrics.Found{{ID: 7, Track: "Found", Artist: "A", Synced: "[00:01.00]hola"}})
			return
		}
		_, _ = w.Write([]byte("[]"))
	}))
	defer srv.Close()

	dir := t.TempDir()
	song := func(name string) Song {
		p := filepath.Join(dir, name+".mp3")
		_ = os.WriteFile(p, nil, 0o644)
		return Song{Path: p, Title: name, Artist: "A"}
	}
	found, missing, local := song("Found"), song("Nothing"), song("Local")
	_ = os.WriteFile(filepath.Join(dir, "Local.lrc"), []byte("[00:01.00]ya está\n"), 0o644)

	data := filepath.Join(dir, "data")
	fd := &lyrics.Finder{Store: lyrics.NewStore(data), Web: &lyrics.LRCLIB{Base: srv.URL}}
	defer func(d time.Duration) { lyrBatchNap = d }(lyrBatchNap)
	lyrBatchNap = 10 * time.Millisecond
	var asleep atomic.Bool
	asleep.Store(true)
	go func() { time.Sleep(50 * time.Millisecond); asleep.Store(false) }()

	n, err := lyricsBatch(context.Background(), fd, []Song{found, missing, local}, &asleep, time.Millisecond, func(int, int) {})
	if err != nil || n != 1 {
		t.Fatalf("first run: found %d, err %v; want 1", n, err)
	}
	if asked.Load() == 0 {
		t.Fatal("never asked LRCLIB")
	}
	if !fd.Store.Settled(found.Path) || !fd.Store.Settled(missing.Path) {
		t.Error("found and missed songs are not remembered")
	}
	if fd.Store.Settled(local.Path) {
		t.Error("the song with its own .lrc went to the internet")
	}
	if _, err := os.Stat(filepath.Join(data, "choices.json")); err != nil {
		t.Errorf("choices.json not written at the end: %v", err)
	}
	before := asked.Load()
	if n, _ := lyricsBatch(context.Background(), fd, []Song{found, missing, local}, &asleep, time.Millisecond, func(int, int) {}); n != 0 || asked.Load() != before {
		t.Errorf("second run asked again: found %d, %d more requests", n, asked.Load()-before)
	}
	if _, err := os.Stat(filepath.Join(dir, "Found.lrc")); err == nil {
		t.Error("wrote a .lrc into the music folder")
	}
}
