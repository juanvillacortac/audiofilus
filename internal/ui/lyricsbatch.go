package ui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/juanvillacortac/audiofilus/internal/lyrics"
	"github.com/juanvillacortac/audiofilus/internal/ytm"
)

// Buscar en LRCLIB las letras que le faltan a la biblioteca (Ajustes → En
// línea), y la de cada canción que se baja de YouTube Music. Lo encontrado
// queda en data/lyrics como cuando se abre la letra de una canción (el
// Finder de siempre): no se escribe nada en la carpeta de música.
//
// Pensado para la consola, que no debe ir lenta ni gastar batería por esto:
//   - Va en su propia goroutine, no en la cola de descargas (que tiene un
//     tope de 20 minutos por trabajo y dejaría las descargas esperando).
//   - Una canción cada vez, y tras cada pregunta a internet una pausa
//     (lyrBatchPause): la wifi descansa entre ráfagas y LRCLIB no recibe una
//     avalancha.
//   - Se salta, sin abrir el archivo, lo que ya está resuelto o se buscó hace
//     poco sin éxito (Store.Settled); lo demás lee solo la carpeta y las
//     etiquetas, como al abrir la letra.
//   - Con la pantalla apagada (el sleep) espera: el bolsillo es para escuchar.
//   - choices.json se escribe cada lyrBatchFlush canciones, no en cada una.
// Se puede parar desde la misma baldosa; lo hecho queda, y al volver a
// empezar sigue por donde iba.

const (
	lyrBatchPause = 1500 * time.Millisecond
	lyrBatchFlush = 50
)

// lyrBatchNap es cada cuánto mira, con la pantalla apagada, si ya se
// despertó (las pruebas lo acortan).
var lyrBatchNap = 5 * time.Second

// lyrBatchState es el lote en marcha.
type lyrBatchState struct {
	cancel context.CancelFunc // nil si no hay ninguno
	job    *ytJob             // su fila en Descargas
	asleep atomic.Bool        // la pantalla está apagada: el lote espera
}

// lyricsBatchSub es lo que dice la baldosa: cómo va, o qué hace.
func (a *App) lyricsBatchSub() string {
	if j := a.lyrBatch.job; a.lyrBatch.cancel != nil && j != nil {
		if j.total > 0 {
			return T("lyr_batch_stop", int(100*j.done/j.total))
		}
		return T("lyr_batch_stop", 0)
	}
	return T("lyr_batch_sub")
}

// toggleLyricsBatch empieza a buscar las letras que faltan o, si ya se está
// buscando, para.
func (a *App) toggleLyricsBatch() {
	if a.lyrBatch.cancel != nil {
		a.lyrBatch.cancel()
		a.lyrBatch.cancel, a.lyrBatch.job = nil, nil
		return
	}
	if a.local == nil || a.offline || a.cfg.UI.LyricsOffline {
		return
	}
	fd := *a.lyricsFinder() // una copia: el de la interfaz cambia su Web
	songs := slices.Clone(a.local.Songs)
	ctx, cancel := context.WithCancel(context.Background())
	j := &ytJob{track: ytm.Track{ID: "lyrics:" + time.Now().String(), Title: T("set_lyr_batch"), Artists: []string{N("n_songs", len(songs))}},
		podcast: true, state: jobResolve}
	var found int
	j.after = func(string) {
		// Después del "listo" del trabajo, para que se vea este aviso.
		a.metaLater(func() {
			if a.lyrBatch.job == j {
				a.lyrBatch.cancel, a.lyrBatch.job = nil, nil
			}
			a.flash(T("lyr_batch_done", found))
		})
	}
	a.addJob(j)
	a.lyrBatch.cancel, a.lyrBatch.job = cancel, j
	progress := a.ytReporter(j)
	go func() {
		defer cancel()
		var err error
		found, err = lyricsBatch(ctx, &fd, songs, &a.lyrBatch.asleep, lyrBatchPause, func(done, total int) {
			progress(ytm.Progress{Stage: "download", Done: int64(done), Total: int64(max(total, 1))})
		})
		if errors.Is(err, context.Canceled) {
			err = nil // parado a mano: lo encontrado se queda, como si acabara
		}
		a.yt.events <- ytEvent{job: j, fin: true, err: err}
		ebiten.ScheduleFrame()
	}()
}

// lyricsBatch busca la letra de cada canción de songs que aún no la tenga
// resuelta y devuelve cuántas encontró en internet. Espera mientras asleep, y
// pause tras cada pregunta a internet.
func lyricsBatch(ctx context.Context, fd *lyrics.Finder, songs []Song, asleep *atomic.Bool, pause time.Duration, progress func(done, total int)) (int, error) {
	fd.Store.Hold()
	defer fd.Store.Flush(true)
	var todo []Song
	for _, s := range songs {
		if lyrics.IsLocal(s.Path) && !fd.Store.Settled(s.Path) {
			todo = append(todo, s)
		}
	}
	wait := func(d time.Duration) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(d):
			return nil
		}
	}
	found := 0
	for i, s := range todo {
		progress(i, len(todo))
		for asleep.Load() {
			if err := wait(lyrBatchNap); err != nil {
				return found, err
			}
		}
		if ctx.Err() != nil {
			return found, ctx.Err()
		}
		o := fd.Find(ctx, s.Path, lyrics.Query{Title: s.Title, Artist: s.Artist, Album: s.Album})
		if strings.HasPrefix(o.ID, "lrclib:") {
			found++
		}
		if (i+1)%lyrBatchFlush == 0 {
			_ = fd.Store.Flush(false)
		}
		// Settled tras Find: se preguntó a internet (encontrada o no). Si la
		// tenía a mano no hubo red y no hace falta esperar.
		if fd.Web != nil && fd.Store.Settled(s.Path) {
			if err := wait(pause); err != nil {
				return found, err
			}
		}
	}
	progress(len(todo), len(todo))
	return found, nil
}

// ytLyrics busca, en segundo plano, la letra de una canción recién bajada de
// YouTube Music (con su duración, que afina la búsqueda), para que esté
// cuando se abra.
func (a *App) ytLyrics(t ytm.Track, path string) {
	if path == "" || a.offline || a.cfg.UI.LyricsOffline || !lyrics.IsLocal(path) {
		return
	}
	fd := *a.lyricsFinder()
	q := lyrics.Query{Title: t.Title, Artist: t.Artist(), Album: t.Album, Duration: t.Seconds()}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		fd.Find(ctx, path, q)
	}()
}
