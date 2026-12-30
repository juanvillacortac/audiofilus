package ui

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/juanvillacortac/audiofilus/internal/podcast"
)

// Importar y exportar las suscripciones como OPML, el formato que usan otros
// reproductores (AntennaPod, Pocket Casts...): para importar se buscan los
// archivos .opml en data/podcasts/import/ y en las carpetas de música (como
// los del tracker en data/tracker/import/); para exportar se deja
// "audiofilus podcasts/podcasts <fecha>.opml" en la primera carpeta de música.
// En el móvil no hay carpetas a la vista, así que no hay ni una cosa ni otra.

// podOPML es lo que vuelve de leer un archivo .opml elegido.
type podOPML struct {
	shows []podcast.Show
	err   error
}

// podImportDir es la carpeta propia para dejar archivos .opml que importar.
func (a *App) podImportDir() string { return filepath.Join(a.podDir(), "import") }

// podFindOPML busca los .opml que haya (en segundo plano: recorre las carpetas
// de música) y luego los ofrece en un menú.
func (a *App) podFindOPML() {
	p := &a.pod
	a.flash(T("tk_searching"))
	dirs := append([]string{a.podImportDir()}, a.cfg.MusicDirs...)
	go func() {
		var out []string
		for _, d := range dirs {
			_ = filepath.WalkDir(d, func(path string, e fs.DirEntry, err error) error {
				switch {
				case err != nil:
					return nil // una carpeta que no se puede leer: se sigue con las demás
				case len(out) >= importMax:
					return fs.SkipAll
				case e.IsDir() && strings.HasPrefix(e.Name(), ".") && path != d:
					return filepath.SkipDir
				case !e.IsDir() && strings.ToLower(filepath.Ext(path)) == ".opml":
					out = append(out, path)
				}
				return nil
			})
		}
		sort.Slice(out, func(i, j int) bool {
			return strings.ToLower(filepath.Base(out[i])) < strings.ToLower(filepath.Base(out[j]))
		})
		p.opmlFiles <- out
		ebiten.ScheduleFrame()
	}()
}

// podOPMLMenu ofrece los archivos .opml encontrados.
func (a *App) podOPMLMenu(files []string) {
	if len(files) == 0 {
		a.flash(T("pd_import_none"))
		return
	}
	items := make([]menuItem, 0, len(files))
	for _, f := range files {
		items = append(items, menuItem{label: filepath.Base(f), icon: "note", do: func() { a.podImportOPML(f) }})
	}
	a.menu = &menu{title: T("pd_import_opml"), subtitle: fmt.Sprintf("%d .opml", len(files)), items: items}
}

// podImportOPML lee un archivo .opml en segundo plano.
func (a *App) podImportOPML(file string) {
	p := &a.pod
	go func() {
		r := podOPML{}
		if f, err := os.Open(file); err == nil {
			r.shows, r.err = podcast.ParseOPML(f)
			f.Close()
		} else {
			r.err = err
		}
		p.opmlIn <- r
		ebiten.ScheduleFrame()
	}()
}

// importSubs suscribe de golpe a los podcasts de un OPML: los que ya estaban
// no se repiten, se guardan todos de una vez y se leen sus RSS (podFetch limita
// cuántos a la vez). El que viene sin nombre se queda con su dirección hasta
// que llegue el RSS, como al añadirlo a mano (podAskURL).
func (a *App) importSubs(shows []podcast.Show) {
	added, dup := 0, 0
	for _, s := range shows {
		if a.subOf(s.Feed) != nil {
			dup++
			continue
		}
		if s.Title == "" {
			s.Title = s.Feed
		}
		a.pod.subs = append(a.pod.subs, &subscription{Show: s})
		added++
		a.podFetch(s, false)
	}
	if added > 0 {
		a.savePodcasts()
	}
	if dup > 0 {
		a.flash(T("pd_imported_dup", added, dup))
	} else {
		a.flash(T("pd_imported", added))
	}
}

// podExportOPML deja las suscripciones como un .opml en la primera carpeta de
// música, dentro de "audiofilus podcasts/".
func (a *App) podExportOPML() {
	if len(a.cfg.MusicDirs) == 0 {
		a.flash(T("tk_no_folder"))
		return
	}
	shows := make([]podcast.Show, 0, len(a.pod.subs))
	for _, s := range a.pod.subs {
		shows = append(shows, s.Show)
	}
	dir := filepath.Join(a.cfg.MusicDirs[0], "audiofilus podcasts")
	name := "podcasts " + time.Now().Format("2006-01-02") + ".opml"
	err := os.MkdirAll(dir, 0o755)
	if err == nil {
		var f *os.File
		if f, err = os.Create(filepath.Join(dir, name)); err == nil {
			err = podcast.WriteOPML(f, shows)
			f.Close()
		}
	}
	if err != nil {
		a.flash(T("pd_export_failed", err))
	} else {
		a.flash(T("pd_exported", name))
	}
}

// pollPodOPML atiende lo que vuelve de buscar o leer archivos .opml. Va en cada
// Update.
func (a *App) pollPodOPML() {
	p := &a.pod
	select {
	case files := <-p.opmlFiles:
		a.podOPMLMenu(files)
	default:
	}
	select {
	case r := <-p.opmlIn:
		if r.err != nil {
			a.flash(T("pd_opml_failed", r.err))
		} else {
			a.importSubs(r.shows)
		}
	default:
	}
}
