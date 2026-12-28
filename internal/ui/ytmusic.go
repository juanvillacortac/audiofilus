package ui

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/juanvillacortac/audiofilus/internal/radio"
	"github.com/juanvillacortac/audiofilus/internal/remote"
	"github.com/juanvillacortac/audiofilus/internal/ytm"
)

// YouTube Music en Buscar. Solo si el usuario puso su propio yt-dlp junto a
// audiofilus (ytm.Find): al terminar de escribir se busca también allí y los
// resultados salen debajo de los de la biblioteca, marcados si probablemente
// ya está la canción (por su youtube_id en .library.json de ytm-gym o por
// artista y título). A o Start abren su menú: escucharla sin guardarla (se
// baja a una caché en /tmp y suena), descargarla a la biblioteca con la
// estructura de ytm-gym (y la biblioteca se pone al día sola) o, si ya está,
// poner la propia.
//
// yt-dlp tarda (en la consola, ~15 s en sacar la URL y, al descargar, otro
// tanto en pasar a MP3), así que todo es un trabajo con su estado: una barra
// sobre la ayuda de abajo dice qué se está haciendo y cuánto va, un icono
// arriba cuenta las descargas, y el panel de Descargas las lista. Escuchar va
// aparte y enseguida (si se pide otra, la anterior se cancela); las descargas,
// en cola y de una en una, para no ahogar la consola.

// ytCacheKeep son las canciones escuchadas que se guardan en la caché.
const ytCacheKeep = ytm.CacheKeep

// ytCache es la caché de lo que se escucha sin guardar (en data/, en la
// tarjeta: ytm.CacheDir); la pone initYT.
var ytCache string

// ytCacheDir es la caché de lo que se escucha sin guardar.
func ytCacheDir() string {
	if ytCache == "" {
		return filepath.Join(os.TempDir(), "audiofilus-ytm") // las capturas, sin App
	}
	return ytCache
}

// streamTrack es la canción de YouTube Music que suena sin estar guardada (la
// de la caché), si es eso lo que suena.
func (a *App) streamTrack() (ytm.Track, bool) {
	p := a.playingSong.Path
	if p == "" || filepath.Dir(p) != ytCacheDir() || !strings.HasSuffix(p, ".m4a") {
		return ytm.Track{}, false
	}
	t := ytm.Track{ID: strings.TrimSuffix(filepath.Base(p), ".m4a"), Title: a.playingSong.Title, Album: a.playingSong.Album}
	if a.playingSong.Artist != "" {
		t.Artists = strings.Split(a.playingSong.Artist, ", ")
	}
	return t, true
}

// streamSavable es la canción en streaming si aún no se guardó ni se está
// guardando.
func (a *App) streamSavable() (ytm.Track, bool) {
	t, ok := a.streamTrack()
	if !ok || a.yt.ids[t.ID] {
		return t, false
	}
	for _, j := range a.yt.jobs {
		if !j.listen && j.track.ID == t.ID && j.state != jobError {
			return t, false
		}
	}
	return t, true
}

// Estados de un trabajo de YouTube Music.
const (
	jobWaiting  = iota // en la cola de descargas
	jobResolve         // yt-dlp sacando la URL
	jobDownload        // bajando (done/total)
	jobConvert         // pasando a MP3, la portada...
	jobDone
	jobError
)

// ytJob es escuchar o descargar una canción.
type ytJob struct {
	track  ytm.Track
	listen bool
	remote bool // de un servidor (si no, de YouTube Music)
	// run hace el trabajo (las descargas de un servidor); si es nil, es una
	// descarga de YouTube Music.
	run         func(ctx context.Context, progress func(ytm.Progress)) (string, error)
	podcast     bool              // un episodio de podcast (icono y sin reescanear la biblioteca)
	mp3         bool              // convertir a MP3 (si no, el .m4a de YouTube tal cual)
	after       func(path string) // lo que se hace al terminar bien (poner el episodio)
	state       int
	done, total int64
	path        string
	err         error
}

// active dice si el trabajo aún no terminó.
func (j *ytJob) active() bool { return j.state < jobDone }

// ytEvent es un aviso de un trabajo, desde su goroutine.
type ytEvent struct {
	job  *ytJob
	p    ytm.Progress
	fin  bool
	path string
	err  error
}

// ytState es YouTube Music en la interfaz.
type ytState struct {
	bin     string // el yt-dlp ("" si no hay: no se ofrece nada)
	query   string // lo último que se buscó allí
	pending bool   // esperando la respuesta de esa búsqueda
	tracks  []ytm.Track
	albums  []ytm.Album    // los álbumes de esa búsqueda (van arriba)
	lists   []ytm.Playlist // las listas públicas (debajo de los álbumes)
	results chan ytSearchDone
	album   chan ytAlbumDone // las canciones de un álbum abierto
	// play es el álbum que se escucha sin guardar: suena play[next-1] (o
	// está cargando) y la siguiente se pide cuando esa empieza a sonar, así
	// en la caché solo hay una o dos de más.
	play     []ytm.Track
	next     int
	fetching bool
	added    chan string // la siguiente ya está en la caché: se pone a la cola
	events   chan ytEvent
	queue    chan *ytJob        // las descargas, para el trabajador
	jobs     []*ytJob           // los trabajos, el último al final
	cancel   context.CancelFunc // para la escucha en curso
	bgScan   *Scan              // la biblioteca, poniéndose al día tras descargar
	rescan   bool               // algo terminó durante bgScan: otra al acabar
	sel      int                // la fila elegida en Descargas
	scr      scroller           // su desplazamiento con el dedo
	// Para "ya la tienes": los youtube_id de .library.json y las canciones por
	// artista y título, de la biblioteca keysOf.
	ids    map[string]bool
	keys   map[string]Song
	keysOf *Library
}

type ytSearchDone struct {
	query  string
	tracks []ytm.Track
	albums []ytm.Album
	lists  []ytm.Playlist
	err    error
}

type ytAlbumDone struct {
	al     ytm.Album
	list   bool // es una lista pública, no un álbum (al lleva su id, título y autor)
	tracks []ytm.Track
	err    error
}

// initYT busca el yt-dlp del usuario y arranca el trabajador de descargas.
func (a *App) initYT() {
	a.yt.results = make(chan ytSearchDone, 4)
	a.yt.album = make(chan ytAlbumDone, 4)
	a.ytx.results, a.ytx.mood = make(chan ytxResult, 8), -1 // la pantalla (ytexplore.go)
	a.yt.added = make(chan string, 4)
	a.yt.events = make(chan ytEvent, 256)
	// Con sitio para una lista entera (ytm.PlaylistTracks trae hasta mil):
	// si se llenara, ponerlas en la cola trabaría la interfaz.
	a.yt.queue = make(chan *ytJob, 2048)
	a.yt.ids = map[string]bool{}
	if a.offline {
		return
	}
	ytCache = ytm.CacheDir(a.paths.Data)
	a.yt.bin = ytm.Find(a.paths.Base)
	if a.yt.bin != "" {
		a.loadHaveIDs()
	}
	bin := a.yt.bin
	// El trabajador de descargas (de YouTube Music y de los servidores), de
	// una en una.
	go func() {
		for j := range a.yt.queue {
			dir := ""
			if dirs := a.cfg.MusicDirs; len(dirs) > 0 {
				dir = dirs[0]
			}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
			var path string
			var err error
			if j.run != nil {
				path, err = j.run(ctx, a.ytReporter(j))
			} else {
				path, err = ytm.Download(ctx, bin, j.track, dir, ytCacheDir(), j.mp3, a.ytReporter(j))
			}
			cancel()
			a.yt.events <- ytEvent{job: j, fin: true, path: path, err: err}
			ebiten.ScheduleFrame()
		}
	}()
}

// ytReporter manda el progreso de j a la interfaz (sin bloquear: si se
// acumulan, se pierde alguno, no importa).
func (a *App) ytReporter(j *ytJob) func(ytm.Progress) {
	return func(p ytm.Progress) {
		select {
		case a.yt.events <- ytEvent{job: j, p: p}:
			ebiten.ScheduleFrame()
		default:
		}
	}
}

// ytSearchFor abre Buscar con q en YouTube Music: desde el menú de un
// artista o de un álbum, para encontrar (y descargar) más de lo suyo.
func (a *App) ytSearchFor(q string) {
	q = strings.TrimSpace(q)
	if a.yt.bin == "" || q == "" {
		return
	}
	rs := []rune(q)
	if len(rs) > 40 { // lo que cabe en la caja de Buscar
		rs = rs[:40]
	}
	a.screen, a.libTab, a.tabFocus = LibraryScreen, tabSearch, false
	s := &a.search
	s.query, s.scope, s.lastQuery, s.typing, s.sel = rs, scopeYT, "", false, 0
	a.searchOnline(string(rs))
	a.updateSearchResults()
}

// ytMoreItems son las entradas de YouTube Music del menú de un artista o
// un álbum (nada si no hay yt-dlp).
func (a *App) ytMoreItems(artist, album string) []menuItem {
	if a.yt.bin == "" || a.mobile() {
		return nil
	}
	var items []menuItem
	if album != "" {
		q := strings.TrimSpace(artist + " " + album)
		items = append(items, menuItem{label: T("ytm_more_album"), icon: "search", do: func() { a.ytSearchFor(q) }})
	}
	if artist != "" {
		items = append(items, menuItem{label: T("ytm_more_artist"), icon: "search", do: func() { a.ytSearchFor(artist) }})
	}
	return items
}

// ytSearch busca q en YouTube Music en segundo plano.
func (a *App) ytSearch(q string) {
	q = strings.TrimSpace(q)
	if a.yt.bin == "" || q == "" || q == a.yt.query {
		return
	}
	a.yt.query, a.yt.tracks, a.yt.albums, a.yt.lists, a.yt.pending = q, nil, nil, nil, true
	a.loadHaveIDs()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		// Las canciones, los álbumes y las listas a la vez; si falla la de
		// álbumes o la de listas, quedan las canciones.
		var albums []ytm.Album
		var lists []ytm.Playlist
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			var err error
			if albums, err = ytm.SearchAlbums(ctx, q); err != nil {
				log.Printf("youtube music album search: %v", err)
			}
		}()
		go func() {
			defer wg.Done()
			var err error
			if lists, err = ytm.SearchPlaylists(ctx, q); err != nil {
				log.Printf("youtube music playlist search: %v", err)
			}
		}()
		res, err := ytm.Search(ctx, q)
		wg.Wait()
		a.yt.results <- ytSearchDone{q, res, albums, lists, err}
		ebiten.ScheduleFrame() // la interfaz puede estar esperando eventos
	}()
}

// updateYT recoge lo que terminó o avanzó en segundo plano. Va en cada Update.
func (a *App) updateYT() {
	for {
		select {
		case r := <-a.yt.results:
			if r.query != a.yt.query {
				continue // se buscó otra cosa mientras
			}
			a.yt.pending = false
			if r.err != nil {
				// Sin red (o YouTube no responde): sin aviso; la búsqueda se
				// queda con lo de la biblioteca.
				log.Printf("youtube music search: %v", r.err)
				continue
			}
			a.yt.tracks, a.yt.albums, a.yt.lists = r.tracks, r.albums, r.lists
			a.search.lastQuery = "" // vuelve a juntar los resultados
			a.updateSearchResults()
		case e := <-a.yt.events:
			a.ytEvent(e)
		case r := <-a.yt.album:
			a.ytAlbumMenu(r)
		case path := <-a.yt.added:
			a.yt.fetching = false
			if path != "" {
				a.send("add", path)
			}
		default:
			a.ytScanDone()
			a.ytAlbumNext()
			return
		}
	}
}

// ytEvent aplica un aviso de un trabajo.
func (a *App) ytEvent(e ytEvent) {
	j := e.job
	if !e.fin {
		if !j.active() {
			return
		}
		switch e.p.Stage {
		case "resolve":
			j.state = jobResolve
		case "download":
			j.state, j.done, j.total = jobDownload, e.p.Done, e.p.Total
		case "convert":
			j.state = jobConvert
		}
		return
	}
	j.path, j.err = e.path, e.err
	if e.err != nil {
		j.state = jobError
		if !errors.Is(e.err, context.Canceled) {
			a.flash(ytErrText(e.err))
		}
		return
	}
	j.state = jobDone
	if j.after != nil {
		j.after(j.path)
	}
	if j.podcast {
		a.flash(T("ytm_saved", j.track.Title))
		return
	}
	if j.listen {
		a.send("load", "0", j.path)
		a.screen = NowPlaying
		return
	}
	if !j.remote {
		a.yt.ids[j.track.ID] = true
		a.ytLyrics(j.track, j.path) // su letra, para cuando se abra (lyricsbatch.go)
	}
	a.flash(T("ytm_saved", j.track.Title))
	a.ytRescan()
}

// ytRescan pone al día la biblioteca tras una descarga. Si ya se estaba
// leyendo, se vuelve a leer al acabar: esa lectura pudo empezar antes de
// que esta canción (o su lista) estuviera en la tarjeta.
func (a *App) ytRescan() {
	if a.yt.bgScan != nil {
		a.yt.rescan = true
		return
	}
	a.yt.bgScan = StartScan(a.paths, a.cfg.MusicDirs)
}

// ytScanDone recoge la biblioteca puesta al día tras una descarga.
func (a *App) ytScanDone() {
	if a.yt.bgScan == nil {
		return
	}
	if lib, err, ok := a.yt.bgScan.Result(); ok {
		a.yt.bgScan = nil
		if err == nil && lib != nil && len(lib.Songs) > 0 {
			a.setLocal(lib)
			a.search.lastQuery = ""
		}
		if a.yt.rescan {
			a.yt.rescan = false
			a.ytRescan()
		}
	}
}

// addJob apunta un trabajo (se quedan los 40 últimos).
func (a *App) addJob(j *ytJob) {
	a.yt.jobs = append(a.yt.jobs, j)
	if n := len(a.yt.jobs); n > 40 {
		for k, old := range a.yt.jobs {
			if !old.active() {
				a.yt.jobs = append(a.yt.jobs[:k], a.yt.jobs[k+1:]...)
				break
			}
		}
	}
}

// ytPlay baja t a la caché y la pone a sonar. Si se estaba bajando otra para
// escuchar, se cancela.
func (a *App) ytPlay(t ytm.Track) {
	a.yt.play = nil // lo que se escuchaba de un álbum ya no sigue
	if a.yt.cancel != nil {
		a.yt.cancel()
	}
	j := &ytJob{track: t, listen: true, state: jobResolve}
	a.addJob(j)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	a.yt.cancel = cancel
	bin, dir := a.yt.bin, ytCacheDir()
	go func() {
		defer cancel()
		path, err := ytm.Fetch(ctx, bin, t, dir, ytCacheKeep, a.ytReporter(j))
		a.yt.events <- ytEvent{job: j, fin: true, path: path, err: err}
		ebiten.ScheduleFrame()
	}()
}

// ytDownload pone t en la cola de descargas. Con ffmpeg pregunta antes si
// guardarla tal cual (el .m4a de YouTube) o pasarla a MP3; en una consola
// con poca memoria recomienda no convertir (ffmpeg casi duplica lo que ocupa
// la descarga, y es un minuto o dos de CPU por canción).
func (a *App) ytDownload(t ytm.Track) {
	if len(a.cfg.MusicDirs) == 0 {
		return
	}
	for _, j := range a.yt.jobs {
		if !j.listen && j.track.ID == t.ID && (j.active() || j.state == jobDone) {
			a.openDownloads() // ya está: se enseña
			return
		}
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		a.ytQueue(t, false) // sin ffmpeg no hay MP3
		return
	}
	keepNote, mp3Note := T("ytm_fmt_quality"), ""
	if lowMemory() {
		keepNote, mp3Note = T("ytm_fmt_recommended"), T("ytm_fmt_memory")
	}
	a.menu = &menu{title: T("ytm_download"), subtitle: t.Title, cols: 1, items: []menuItem{
		{label: T("ytm_fmt_keep"), icon: "download", note: keepNote, close: true, do: func() { a.ytQueue(t, false) }},
		{label: T("ytm_fmt_mp3"), icon: "download", note: mp3Note, close: true, do: func() { a.ytQueue(t, true) }},
	}}
}

// ytQueue pone la descarga de t en la cola, en .m4a o en MP3.
func (a *App) ytQueue(t ytm.Track, mp3 bool) {
	j := &ytJob{track: t, state: jobWaiting, mp3: mp3}
	a.addJob(j)
	a.yt.queue <- j
	a.flash(T("ytm_queued", t.Title))
}

// downloadJobs son las descargas (no lo que se escucha sin guardar, que solo
// sale en la barra de abajo mientras carga), de la más nueva a la más vieja.
func (a *App) downloadJobs() []*ytJob {
	var out []*ytJob
	for k := len(a.yt.jobs) - 1; k >= 0; k-- {
		if j := a.yt.jobs[k]; !j.listen {
			out = append(out, j)
		}
	}
	return out
}

// ytDownloads es cuántas descargas faltan.
func (a *App) ytDownloads() int {
	n := 0
	for _, j := range a.yt.jobs {
		if !j.listen && j.active() {
			n++
		}
	}
	return n
}

// ytMenu es el menú de un resultado de YouTube Music.
func (a *App) ytMenu(r searchResult) {
	t := r.yt
	sub := t.Artist()
	if t.Album != "" {
		sub += " · " + t.Album
	}
	if t.Duration != "" {
		sub += " · " + t.Duration
	}
	m := &menu{title: t.Title, subtitle: sub}
	if r.have {
		if s, ok := a.ownSong(t); ok {
			m.items = append(m.items, menuItem{label: T("ytm_play_own"), icon: "disc", do: func() {
				a.openResult(searchResult{kind: resSong, song: s})
			}})
		}
	}
	m.items = append(m.items,
		menuItem{label: T("ytm_listen"), icon: "play", do: func() { a.ytPlay(t) }},
		menuItem{label: T("ytm_download"), icon: "download", do: func() { a.ytDownload(t) }})
	if len(a.downloadJobs()) > 0 {
		m.items = append(m.items, menuItem{label: T("ytm_jobs"), icon: "list", do: a.openDownloads})
	}
	a.menu = m
}

// openDownloads va a la pantalla de Descargas.
func (a *App) openDownloads() {
	a.screen, a.yt.sel = Downloads, 0
}

// jobText es el estado de un trabajo en palabras, y cuánto va (0..1; -1 si no
// se sabe).
func (j *ytJob) status() (string, float64) {
	switch j.state {
	case jobWaiting:
		return T("ytm_st_wait"), 0
	case jobResolve:
		return T("ytm_st_resolve"), -1
	case jobDownload:
		if j.total > 0 {
			f := float64(j.done) / float64(j.total)
			return T("ytm_st_download", int(f*100)), f
		}
		return T("ytm_st_download", 0), -1
	case jobConvert:
		return T("ytm_st_convert"), -1
	case jobDone:
		if j.listen {
			return T("ytm_st_playing"), 1
		}
		return T("ytm_st_done"), 1
	}
	return T("ytm_st_error"), 0
}

// drawJobBar pinta una barra de progreso de w píxeles: llena hasta f, o un
// bloque que va y viene si no se sabe cuánto va (f < 0).
func (a *App) drawJobBar(dst *ebiten.Image, x, y, w int, f float64) {
	th := a.theme
	rect(dst, x, y, w, 3, withAlpha(th.Dim, 0x50))
	if f < 0 {
		bw := w / 4
		p := math.Abs(math.Mod(a.t*0.8, 2) - 1) // 0..1..0
		rect(dst, x+int(p*float64(w-bw)), y, bw, 3, th.Accent)
		return
	}
	rect(dst, x, y, int(float64(w)*f+0.5), 3, th.Accent)
}

// drawYTBar pinta, sobre la ayuda de abajo, lo que se está haciendo: primero
// la canción que se baja para escuchar y si no, la descarga en curso.
func (a *App) drawYTBar(dst *ebiten.Image) {
	var cur *ytJob
	for _, j := range a.yt.jobs {
		if j.active() && j.state != jobWaiting && (cur == nil || j.listen) {
			cur = j
		}
	}
	if cur == nil && a.status.Loading {
		// Una canción de un servidor que aún se está bajando para sonar.
		cur = &ytJob{track: ytm.Track{Title: a.playingSong.Title}, listen: true, state: jobResolve, remote: true}
	}
	if cur == nil {
		return
	}
	th := a.theme
	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()
	y := h - bottomH - 13
	rect(dst, 0, y, w, 13, withAlpha(th.Shadow, 0xd8))
	rect(dst, 0, y, w, 1, withAlpha(th.Accent, 0x60))
	ic, icCol := "download", th.Accent
	switch {
	case cur.remote && cur.listen && radio.IsRadio(a.playingSong.Path):
		ic = "radio"
	case cur.remote && cur.listen:
		ic, icCol = "server", th.Accent
	case cur.listen:
		ic, icCol = "ytm", ytRed
	}
	drawIcon(dst, ic, margin, y+3, icCol)
	st, f := cur.status()
	if cur.remote && cur.state == jobResolve {
		st = T("srv_fetching")
		if radio.IsRadio(a.playingSong.Path) {
			st = T("rd_connecting")
		}
	}
	label := cur.track.Title
	if n := a.ytDownloads(); !cur.listen && n > 1 {
		label = T("ytm_bar_more", label, n-1)
	}
	barW := 46
	stW := textWidth(st, SmallFace)
	right := w - margin - barW - 6 - stW
	drawTextW(dst, label, SmallFace, margin+12, y+4, right-margin-16, th.Text)
	drawText(dst, st, SmallFace, right, y+4, th.Dim)
	a.drawJobBar(dst, w-margin-barW, y+5, barW, f)
}

// updateDownloads atiende la pantalla de Descargas: arriba y abajo eligen; A
// pone la canción descargada (o reintenta si falló); B vuelve a la pantalla
// de antes.
func (a *App) updateDownloads() {
	in := &a.input
	jobs := a.downloadJobs()
	stream, hasStream := a.streamSavable()
	off := 0
	if hasStream {
		off = 1 // la primera fila es lo que suena en streaming
	}
	n := len(jobs) + off
	switch {
	case in.Pressed(ActBack):
		a.goBack()
	case in.Repeat(ActUp):
		a.yt.sel = max(0, a.yt.sel-1)
	case in.Repeat(ActDown):
		a.yt.sel = min(max(0, n-1), a.yt.sel+1)
	case in.Pressed(ActConfirm) && hasStream && a.yt.sel == 0:
		a.ytDownload(stream)
	case in.Pressed(ActConfirm) && n > 0:
		j := jobs[a.yt.sel-off]
		switch {
		case j.state == jobDone:
			a.send("load", "0", j.path)
			a.screen = NowPlaying
		case j.state == jobError:
			j.state, j.err = jobWaiting, nil
			a.yt.queue <- j
		}
	}
}

// drawDownloads pinta la pantalla de Descargas: cada una con su estado y su
// barra, de la más nueva a la más vieja.
func (a *App) drawDownloads(dst *ebiten.Image) {
	th := a.theme
	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()
	x, top := margin+4, topH+6
	a.drawTopBar(dst, T("ytm_jobs"))
	if a.yt.bin == "" {
		drawTextW(dst, T("ytm_no_ytdlp"), SmallFace, x, top+6, w-2*x, th.Dim)
	}
	const rowH = 22
	rows := max(1, (h-bottomH-14-top-16)/rowH) // sin tapar la barra de progreso
	jobs := a.downloadJobs()
	stream, hasStream := a.streamSavable()
	off := 0
	if hasStream {
		off = 1
	}
	n := len(jobs) + off
	if n == 0 && a.yt.bin != "" {
		drawText(dst, T("ytm_jobs_none"), SmallFace, x, top+6, th.Dim)
	}
	// Con el dedo: se desplaza, y tocar una fila hace lo de A (guardar lo
	// que suena, abrir la descargada, reintentar la que falló).
	first, off, clip := a.touchList(dst, &a.yt.scr, &a.yt.sel, n, x-3, top+3, w-2*x+6, rows*rowH, rowH, func() {
		a.input.inject(ActConfirm)
	})
	whole := dst
	dst = clip
	for i := 0; i <= rows && first+i < n; i++ {
		y := top + 6 + i*rowH - off
		if first+i == a.yt.sel {
			panel(dst, x-3, y-3, w-2*x+6, rowH-2, mix(th.Bg2, th.Accent, 0.3))
		}
		if hasStream && first+i == 0 {
			// Lo que suena en streaming, para guardarlo de una vez.
			drawIcon(dst, "ytm", x-1, y, ytRed)
			st := T("ytm_st_stream")
			stW := textWidth(st, SmallFace)
			drawTextW(dst, stream.Title, SmallFace, x+12, y, w-2*x-stW-20, th.Text)
			drawText(dst, st, SmallFace, w-x-stW, y, th.Accent)
			drawTextW(dst, T("ytm_stream_hint"), SmallFace, x+12, y+9, w-2*x-12, th.Dim)
			continue
		}
		j := jobs[first+i-off]
		ic, icCol := "download", th.Accent
		if j.remote {
			ic = "server"
		}
		if j.podcast {
			ic = "mic"
		}
		if j.state == jobDone {
			ic, icCol = "check", th.Accent2
		}
		drawIcon(dst, ic, x, y, icCol)
		st, f := j.status()
		stW := textWidth(st, SmallFace)
		drawTextW(dst, j.track.Title, SmallFace, x+12, y, w-2*x-stW-20, th.Text)
		stCol := th.Dim
		if j.state == jobError {
			stCol = th.Accent2
		}
		drawText(dst, st, SmallFace, w-x-stW, y, stCol)
		sub := j.track.Artist()
		if j.err != nil {
			sub = ytErrText(j.err)
		}
		drawTextW(dst, sub, SmallFace, x+12, y+9, w-2*x-70, th.Dim)
		if j.active() {
			a.drawJobBar(dst, w-x-50, y+11, 50, f)
		}
	}
	dst = whole
	a.drawHints(dst, []hint{{"A", T("ytm_jobs_open")}, {"B", T("h_back")}, {"SEL", T("h_menu")}})
}

// loadHaveIDs lee los youtube_id de las .library.json de las carpetas de
// música (ytm-gym y las descargas de aquí).
func (a *App) loadHaveIDs() {
	a.yt.ids = map[string]bool{}
	for _, d := range a.cfg.MusicDirs {
		for id := range ytm.LoadLibrary(d) {
			a.yt.ids[id] = true
		}
	}
}

// songKey es artista y título reducidos para comparar: el primer artista y el
// título sin lo que va entre paréntesis o corchetes ni tras " - " (feat.,
// remaster, versión...), sin tildes ni signos.
func songKey(artist, title string) string {
	for _, sep := range []string{" (", " [", " - "} {
		if i := strings.Index(title, sep); i > 0 {
			title = title[:i]
		}
	}
	clean := func(s string) string {
		return strings.Join(strings.FieldsFunc(fold(s), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r)
		}), " ")
	}
	return clean(firstArtist(artist)) + "|" + clean(title)
}

// ownSong es la canción de la biblioteca que probablemente es t.
func (a *App) ownSong(t ytm.Track) (Song, bool) {
	if a.lib == nil {
		return Song{}, false
	}
	if a.yt.keysOf != a.lib {
		a.yt.keys, a.yt.keysOf = map[string]Song{}, a.lib
		for _, s := range a.lib.Songs {
			a.yt.keys[songKey(s.Artist, s.Title)] = s
		}
	}
	a0 := ""
	if len(t.Artists) > 0 {
		a0 = t.Artists[0]
	}
	s, ok := a.yt.keys[songKey(a0, t.Title)]
	return s, ok
}

// ytResults son los resultados de YouTube Music de la búsqueda actual.
func (a *App) ytResults(q string) []searchResult {
	if a.yt.bin == "" || strings.TrimSpace(q) != a.yt.query {
		return nil
	}
	var out []searchResult
	// Primero los álbumes (los tres primeros, los que más casan): buscar
	// "vespertine bjork" es querer el álbum entero, no canciones sueltas.
	for _, al := range a.yt.albums[:min(3, len(a.yt.albums))] {
		sub := T("ytm_album")
		for _, s := range []string{al.Artist, al.Year} {
			if s != "" {
				sub += " · " + s
			}
		}
		out = append(out, searchResult{kind: resYT, main: al.Title, sub: sub, ytAl: &al})
	}
	// Luego las listas públicas (dos: suelen casar peor que los álbumes).
	for _, pl := range a.yt.lists[:min(2, len(a.yt.lists))] {
		sub := T("ytm_playlist")
		if pl.Author != "" {
			sub += " · " + pl.Author
		}
		out = append(out, searchResult{kind: resYT, main: pl.Title, sub: sub, ytPl: &pl})
	}
	for _, t := range a.yt.tracks {
		_, own := a.ownSong(t)
		have := a.yt.ids[t.ID] || own
		sub := t.Artist()
		if t.Duration != "" {
			sub += " · " + t.Duration
		}
		out = append(out, searchResult{kind: resYT, main: t.Title, sub: sub, yt: t, have: have})
	}
	return out
}

// downloadRemote pone en la cola de descargas las canciones de un servidor
// que no estén ya (el archivo original, a la primera carpeta de música).
func (a *App) downloadRemote(songs []Song) {
	n := 0
	for _, s := range songs {
		src, rs, ok := a.remoteSong(s.Path)
		if !ok || len(a.cfg.MusicDirs) == 0 {
			continue
		}
		dup := false
		for _, j := range a.yt.jobs {
			if j.remote && !j.listen && j.track.ID == rs.ID && j.state != jobError {
				dup = true
			}
		}
		if dup {
			continue
		}
		server, dir, store := src.srv.Name, a.cfg.MusicDirs[0], a.store
		j := &ytJob{track: ytm.Track{ID: rs.ID, Title: rs.Title, Artists: []string{rs.Artist}, Album: rs.Album}, remote: true, state: jobWaiting}
		j.run = func(ctx context.Context, progress func(ytm.Progress)) (string, error) {
			progress(ytm.Progress{Stage: "resolve"})
			return store.Download(ctx, rs, server, dir, func(done, total int64) {
				progress(ytm.Progress{Stage: "download", Done: done, Total: max(total, done+1)})
			})
		}
		a.addJob(j)
		a.yt.queue <- j
		n++
	}
	if n > 0 {
		a.flash(T("srv_queued", N("n_songs", n)))
	}
}

// isRemote dice si todas las canciones son de un servidor.
func isRemoteSongs(songs []Song) bool {
	for _, s := range songs {
		if !remote.IsRemote(s.Path) {
			return false
		}
	}
	return len(songs) > 0
}

// ytErrText es el error de YouTube para el usuario: los que piden sesión, con
// qué hacer; el resto, tal cual.
func ytErrText(err error) string {
	switch {
	case errors.Is(err, ytm.ErrBot):
		return T("ytm_bot")
	case errors.Is(err, ytm.ErrLogin):
		return T("ytm_login")
	}
	return T("ytm_error", err)
}

// lowMemory dice si la consola tiene poca memoria (1 GB o menos, como las
// H700): ahí convertir a MP3 al bajar puede dejarla sin ella.
func lowMemory() bool {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return false
	}
	var kb int64
	for _, line := range strings.Split(string(b), "\n") {
		if rest, ok := strings.CutPrefix(line, "MemTotal:"); ok {
			fmt.Sscan(rest, &kb)
			break
		}
	}
	return kb > 0 && kb <= 1536*1024
}

// ytOpenAlbum pide las canciones de un álbum de YouTube Music; su menú se
// abre al llegar (ytAlbumMenu).
func (a *App) ytOpenAlbum(al ytm.Album) {
	a.ytxRemember(ytm.Card{ID: al.ID, Title: al.Title, Sub: al.Artist, Thumb: al.Thumb}) // Recientes (ytexplore.go)
	a.flash(T("srv_loading", al.Title))
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		tracks, err := ytm.AlbumTracks(ctx, al)
		a.yt.album <- ytAlbumDone{al: al, tracks: tracks, err: err}
		ebiten.ScheduleFrame()
	}()
}

// ytOpenPlaylist pide las canciones de una lista pública; su menú es el de
// un álbum (ytAlbumMenu).
func (a *App) ytOpenPlaylist(pl ytm.Playlist) {
	a.ytxRemember(ytm.Card{ID: pl.ID, Title: pl.Title, Sub: pl.Author, Thumb: pl.Thumb})
	a.flash(T("srv_loading", pl.Title))
	go func() {
		// Una lista larga son varias páginas.
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		tracks, err := ytm.PlaylistTracks(ctx, pl)
		a.yt.album <- ytAlbumDone{al: ytm.Album{ID: pl.ID, Title: pl.Title, Artist: pl.Author}, list: true, tracks: tracks, err: err}
		ebiten.ScheduleFrame()
	}()
}

// ytAlbumMenu es el menú de un álbum de YouTube Music (o de una lista):
// escucharlo entero, descargarlo entero y, debajo, cada canción con su menú
// de siempre.
func (a *App) ytAlbumMenu(r ytAlbumDone) {
	if r.err != nil || len(r.tracks) == 0 {
		if r.err != nil {
			a.flash(T("ytm_error", r.err))
		}
		return
	}
	if (a.screen != LibraryScreen || a.libTab != tabSearch) && a.screen != YTMusic {
		return // se fue de Buscar (o de YouTube Music) mientras cargaba
	}
	al, tracks := r.al, r.tracks
	sub := al.Artist
	for _, s := range []string{al.Year, N("n_songs", len(tracks))} {
		if s != "" {
			sub = strings.TrimPrefix(sub+" · "+s, " · ")
		}
	}
	m := &menu{title: al.Title, subtitle: sub, cols: 2, items: []menuItem{
		{label: T("ytm_listen"), icon: "play", do: func() { a.ytPlayAlbum(tracks) }},
		{label: T("ytm_download_all"), icon: "download", do: func() {
			if r.list {
				a.ytDownloadPlaylist(al.ID, al.Title, tracks)
			} else {
				a.ytDownloadAll(tracks, false, nil)
			}
		}},
	}}
	for i, t := range tracks {
		_, own := a.ownSong(t)
		have := a.yt.ids[t.ID] || own
		note := t.Duration
		if r.list && t.Artist() != "" {
			// En una lista cada una es de quien sea: su artista, abajo.
			note = strings.TrimSuffix(t.Artist()+" · "+t.Duration, " · ")
		}
		m.items = append(m.items, menuItem{label: fmt.Sprintf("%d. %s", i+1, t.Title), icon: "note", note: note,
			do: func() { a.ytMenu(searchResult{kind: resYT, main: t.Title, yt: t, have: have}) }})
	}
	a.menu = m
}

// ytPlayAlbum escucha un álbum sin guardarlo: la primera ya, y cada una de
// las siguientes se pide cuando empieza a sonar la anterior (ytAlbumNext).
func (a *App) ytPlayAlbum(tracks []ytm.Track) {
	a.ytPlay(tracks[0])
	a.yt.play, a.yt.next, a.yt.fetching = tracks, 1, false
}

// ytAlbumNext pide la siguiente canción del álbum que se escucha cuando ya
// suena la última que se puso en la cola.
func (a *App) ytAlbumNext() {
	y := &a.yt
	if y.fetching || y.next >= len(y.play) {
		return
	}
	if t, ok := a.streamTrack(); !ok || t.ID != y.play[y.next-1].ID {
		return
	}
	t, bin, dir := y.play[y.next], y.bin, ytCacheDir()
	y.next++
	y.fetching = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		path, err := ytm.Fetch(ctx, bin, t, dir, ytCacheKeep, nil)
		if err != nil {
			log.Printf("youtube music album, next song: %v", err)
			path = ""
		}
		a.yt.added <- path
		ebiten.ScheduleFrame()
	}()
}

// ytDownloadAll pone en la cola de descargas las canciones de un álbum que
// no estén ya, con la misma pregunta del formato que una sola (ytDownload).
// Con anyCopy (una lista), cualquier copia que ya tengas cuenta; si no (un
// álbum), solo la de ese álbum. changed, si no es nil, se llama al ponerlas
// en la cola (o si no faltaba ninguna) y al terminar cada descarga.
func (a *App) ytDownloadAll(tracks []ytm.Track, anyCopy bool, changed func()) {
	if len(a.cfg.MusicDirs) == 0 {
		return
	}
	var todo []ytm.Track
	for _, t := range tracks {
		// Ya la tienes si está en este mismo álbum: la de un recopilatorio
		// no cuenta, que al álbum le faltaría.
		s, own := a.ownSong(t)
		own = own && (anyCopy || strings.EqualFold(s.Album, t.Album))
		queued := false
		for _, j := range a.yt.jobs {
			if !j.listen && j.track.ID == t.ID && (j.active() || j.state == jobDone) {
				queued = true
			}
		}
		if !own && !a.yt.ids[t.ID] && !queued {
			todo = append(todo, t)
		}
	}
	if len(todo) == 0 {
		if changed != nil {
			changed()
		}
		a.openDownloads()
		return
	}
	queue := func(mp3 bool) {
		for _, t := range todo {
			j := &ytJob{track: t, state: jobWaiting, mp3: mp3}
			if changed != nil {
				j.after = func(string) { changed() }
			}
			a.addJob(j)
			a.yt.queue <- j
		}
		if changed != nil {
			changed()
		}
		a.flash(T("srv_queued", N("n_songs", len(todo))))
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		queue(false)
		return
	}
	keepNote, mp3Note := T("ytm_fmt_quality"), ""
	if lowMemory() {
		keepNote, mp3Note = T("ytm_fmt_recommended"), T("ytm_fmt_memory")
	}
	a.menu = &menu{title: T("ytm_download_all"), subtitle: N("n_songs", len(todo)), cols: 1, items: []menuItem{
		{label: T("ytm_fmt_keep"), icon: "download", note: keepNote, close: true, do: func() { queue(false) }},
		{label: T("ytm_fmt_mp3"), icon: "download", note: mp3Note, close: true, do: func() { queue(true) }},
	}}
}
