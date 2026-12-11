package ui

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/juanvillacortac/audiofilus/internal/ytm"
)

// ytDownloadPlaylist descarga una lista pública de YouTube Music y la guarda
// como lista propia (data/playlists/<nombre>.m3u8), con las canciones en su
// orden: las que ya tenías desde ya, y las demás a medida que se bajan. Cada
// canción va a su carpeta de siempre (Artista/Álbum), no a una de la lista:
// así la que ya tenías no se repite. Bajarla otra vez reescribe la misma
// lista, con lo que se haya añadido.
func (a *App) ytDownloadPlaylist(id, name string, tracks []ytm.Track) {
	if len(a.cfg.MusicDirs) == 0 {
		return
	}
	path := ytPlaylistFile(a.playlistsDir(), id, name)
	a.ytDownloadAll(tracks, true, func() { a.ytWritePlaylist(id, path, tracks) })
}

// ytListMark es la línea que marca una lista bajada de YouTube Music, con el
// id de la de YouTube: así bajarla otra vez reescribe esa y no una tuya que
// se llame igual.
func ytListMark(id string) string { return "#YTMPLAYLIST:" + id }

// ytPlaylistFile es el archivo de la lista id en dir: el que ya tenga su
// marca o, si no, uno con su nombre que no exista ("Nombre 2" si ya tienes
// una "Nombre").
func ytPlaylistFile(dir, id, name string) string {
	clean := playlistName(name)
	for i := 1; ; i++ {
		p := filepath.Join(dir, clean+".m3u8")
		if i > 1 {
			p = filepath.Join(dir, fmt.Sprintf("%s %d.m3u8", clean, i))
		}
		f, err := os.Open(p)
		if os.IsNotExist(err) {
			return p
		}
		if err != nil {
			continue
		}
		mine := false
		sc := bufio.NewScanner(f)
		for n := 0; n < 2 && sc.Scan(); n++ {
			mine = mine || strings.TrimSpace(sc.Text()) == ytListMark(id)
		}
		f.Close()
		if mine {
			return p
		}
	}
}

// ytWritePlaylist escribe en path la lista con las canciones de tracks que ya
// están en la biblioteca (bajadas de YouTube, en .library.json, o una copia
// tuya), y la pone al día en la vista de listas.
func (a *App) ytWritePlaylist(id, path string, tracks []ytm.Track) {
	musicDir := a.cfg.MusicDirs[0]
	lib := ytm.LoadLibrary(musicDir)
	var songs []Song
	for _, t := range tracks {
		s, own := a.ownSong(t)
		if rel, ok := lib[t.ID]; ok {
			p := filepath.Join(musicDir, rel)
			if _, err := os.Stat(p); err == nil {
				if !own || s.Path != p {
					s = Song{Path: p, Title: t.Title, Artist: t.Artist(), Album: t.Album}
				}
				own = true
			}
		}
		if own {
			songs = append(songs, s)
		}
	}
	if len(songs) == 0 {
		return // aún no hay ninguna: la lista sale con la primera descarga
	}
	pl := &Playlist{Name: strings.TrimSuffix(filepath.Base(path), ".m3u8"), Path: path, Songs: songs}
	if err := writeM3U(path, songs, ytListMark(id)); err != nil {
		a.flash(T("pl_error", err))
		return
	}
	if a.lib == nil {
		return
	}
	if i := slices.IndexFunc(a.lib.Playlists, func(p *Playlist) bool { return p.Path == path }); i >= 0 {
		a.lib.Playlists[i].Songs = songs
	} else {
		a.lib.Playlists = append(a.lib.Playlists, pl)
		slices.SortFunc(a.lib.Playlists, func(x, y *Playlist) int { return strings.Compare(fold(x.Name), fold(y.Name)) })
	}
	a.refreshPlaylists()
}
