package ui

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/juanvillacortac/audiofilus/internal/ytm"
)

// La pantalla de YouTube Music: lo que enseña sin buscar nada. Novedades
// (álbumes y singles), Éxitos (las listas de éxitos del país de la radio),
// Géneros (sus listas y álbumes) y Recientes (lo que se abrió aquí o en
// Buscar, guardado en data/ytm-recent.json). Abrir una tarjeta es el mismo
// menú de un álbum o una lista de Buscar (ytAlbumMenu): escucharlo o
// bajarlo. Solo sale con yt-dlp, como lo demás de YouTube Music.
//
// Las páginas se piden en segundo plano y vuelven por ytx.results, que se
// atiende en Update: las goroutines no tocan el estado de la pantalla. Se
// piden al entrar en cada pestaña la primera vez, no al arrancar.

// Las pestañas.
const (
	yxNew = iota
	yxCharts
	yxMoods
	yxRecent
	yxCount
)

var ytxTabKeys = [yxCount]string{"yx_new", "yx_charts", "yx_moods", "yx_recent"}

// ytxRecentMax es cuántas tarjetas guarda Recientes.
const ytxRecentMax = 40

// ytxState es la pantalla.
type ytxState struct {
	tab      int
	tabFocus bool
	sel      [yxCount]int
	scr      [yxCount]scroller
	cards    [yxCount][]ytm.Card
	loading  [yxCount]bool
	tried    [yxCount]bool // ya se pidió (aunque fallara): no se insiste solo
	moods    []ytm.Mood
	mood     int // el género abierto en Géneros (-1 la lista de géneros)
	moodList []ytm.Card
	moodSel  int
	moodScr  scroller
	results  chan ytxResult
	recentOK bool // Recientes ya se leyó del disco
}

type ytxResult struct {
	tab   int
	gl    string // el país con que se pidió (Éxitos)
	mood  string // el género pedido ("" la lista de géneros o las otras pestañas)
	cards []ytm.Card
	moods []ytm.Mood
	err   error
}

// ytxLang es el idioma para YouTube (el de la interfaz; el chino, el de China
// continental si no es el de Taiwán).
func ytxLang() string {
	if lang == "zh" {
		return "zh-CN"
	}
	return lang
}

// ytxLoad pide una pestaña (o, en Géneros con uno abierto, sus listas).
func (a *App) ytxLoad(tab int) {
	x := &a.ytx
	if tab == yxRecent || x.loading[tab] || a.offline {
		return
	}
	x.loading[tab], x.tried[tab] = true, true
	hl, gl := ytxLang(), a.country()
	var mood ytm.Mood
	if tab == yxMoods && x.mood >= 0 && x.mood < len(x.moods) {
		mood = x.moods[x.mood]
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		res := ytxResult{tab: tab, gl: gl, mood: mood.Params}
		switch {
		case tab == yxNew:
			res.cards, res.err = ytm.NewReleases(ctx, hl, gl)
		case tab == yxCharts:
			res.cards, res.err = ytm.Charts(ctx, hl, gl)
		case mood.Params != "":
			res.cards, res.err = ytm.MoodLists(ctx, mood, hl, gl)
		default:
			res.moods, res.err = ytm.Moods(ctx, hl, gl)
		}
		x.results <- res
		ebiten.ScheduleFrame()
	}()
}

// updateYTXResults recoge lo que llegó. Va en cada Update.
func (a *App) updateYTXResults() {
	x := &a.ytx
	for {
		select {
		case res := <-x.results:
			x.loading[res.tab] = false
			if res.tab == yxCharts && res.gl != a.country() {
				a.ytxLoad(yxCharts) // se cambió de país mientras cargaba
				continue
			}
			if res.err != nil {
				a.flash(T("ytm_error", ytErrText(res.err)))
				continue
			}
			switch {
			case res.tab == yxMoods && res.mood == "":
				x.moods = res.moods
			case res.tab == yxMoods:
				if x.mood >= 0 && x.mood < len(x.moods) && x.moods[x.mood].Params == res.mood {
					x.moodList, x.moodSel = res.cards, 0
				}
			default:
				x.cards[res.tab], x.sel[res.tab] = res.cards, 0
			}
		default:
			return
		}
	}
}

// ytxRecentFile es donde se guarda Recientes.
func (a *App) ytxRecentFile() string { return filepath.Join(a.paths.Data, "ytm-recent.json") }

// ytxRecent es Recientes, leído del disco la primera vez.
func (a *App) ytxRecent() []ytm.Card {
	x := &a.ytx
	if !x.recentOK {
		x.recentOK = true
		if b, err := os.ReadFile(a.ytxRecentFile()); err == nil {
			_ = json.Unmarshal(b, &x.cards[yxRecent])
		}
	}
	return x.cards[yxRecent]
}

// ytxRemember pone c al principio de Recientes (sin repetirla) y lo guarda.
func (a *App) ytxRemember(c ytm.Card) {
	list := []ytm.Card{c}
	for _, o := range a.ytxRecent() {
		if o.ID != c.ID && len(list) < ytxRecentMax {
			list = append(list, o)
		}
	}
	a.ytx.cards[yxRecent] = list
	if b, err := json.Marshal(list); err == nil {
		_ = os.MkdirAll(a.paths.Data, 0o755)
		_ = os.WriteFile(a.ytxRecentFile(), b, 0o644)
	}
}

// ytxOpen abre una tarjeta: el menú del álbum o de la lista, cuando llegan
// sus canciones (ytOpenAlbum y ytOpenPlaylist la ponen en Recientes).
func (a *App) ytxOpen(c ytm.Card) {
	if c.IsAlbum() {
		a.ytOpenAlbum(c.Album())
	} else {
		a.ytOpenPlaylist(c.Playlist())
	}
}

// ytxList son las tarjetas que se ven, con su selección y su scroll.
func (a *App) ytxList() ([]ytm.Card, *int, *scroller) {
	x := &a.ytx
	switch {
	case x.tab == yxMoods:
		return x.moodList, &x.moodSel, &x.moodScr
	case x.tab == yxRecent:
		return a.ytxRecent(), &x.sel[yxRecent], &x.scr[yxRecent]
	}
	return x.cards[x.tab], &x.sel[x.tab], &x.scr[x.tab]
}

// ytxEnter entra en la pestaña actual (updateYTX ya la pidió al verse).
func (a *App) ytxEnter() {
	a.ytx.tabFocus = false
}

// updateYTX atiende la pantalla.
func (a *App) updateYTX() {
	x, in := &a.ytx, &a.input
	// La pestaña que se ve se pide en cuanto se ve (al abrir la pantalla o
	// al pasar por ella con la cruceta), no solo al entrar con A.
	if x.tab != yxRecent && !x.tried[x.tab] {
		a.ytxLoad(x.tab)
	}
	if x.tabFocus {
		switch {
		case in.Repeat(ActUp):
			x.tab = (x.tab + yxCount - 1) % yxCount
		case in.Repeat(ActDown):
			x.tab = (x.tab + 1) % yxCount
		case in.Pressed(ActRight), in.Pressed(ActConfirm):
			a.ytxEnter()
		case in.Pressed(ActBack):
			a.goBack()
		}
		return
	}
	if x.tab == yxMoods && x.mood < 0 {
		a.updateYTXMoods()
		return
	}
	list, sel, _ := a.ytxList()
	n := len(list)
	switch {
	case in.Repeat(ActUp):
		if *sel == 0 {
			x.tabFocus = true
		} else {
			*sel--
		}
	case in.Repeat(ActDown):
		*sel = min(max(0, n-1), *sel+1)
	case in.Pressed(ActLeft):
		x.tabFocus = true
	case in.Pressed(ActBack):
		if x.tab == yxMoods {
			x.mood = -1 // a la lista de géneros
		} else {
			x.tabFocus = true
		}
	case in.Pressed(ActMenu) && x.tab == yxCharts:
		a.openCountryMenu() // los éxitos son de un país
	case (in.Pressed(ActConfirm) || in.Pressed(ActMenu)) && n > 0:
		a.ytxOpen(list[*sel])
	case in.Pressed(ActShuffle) && x.tab != yxRecent:
		a.ytxLoad(x.tab) // otra vez (si falló la red)
	}
}

// updateYTXMoods atiende la lista de géneros.
func (a *App) updateYTXMoods() {
	x, in := &a.ytx, &a.input
	n := len(x.moods)
	sel := &x.sel[yxMoods]
	switch {
	case in.Repeat(ActUp):
		if *sel == 0 {
			x.tabFocus = true
		} else {
			*sel--
		}
	case in.Repeat(ActDown):
		*sel = min(max(0, n-1), *sel+1)
	case in.Pressed(ActLeft), in.Pressed(ActBack):
		x.tabFocus = true
	case in.Pressed(ActConfirm) && n > 0:
		x.mood, x.moodList, x.moodSel, x.moodScr = *sel, nil, 0, scroller{}
		a.ytxLoad(yxMoods)
	case in.Pressed(ActShuffle):
		a.ytxLoad(yxMoods)
	}
}

// ytxCardSub es la línea de abajo de una tarjeta, sin el "Lista •" que
// solo dice lo que ya dice el icono.
func ytxCardSub(c ytm.Card) string {
	if c.IsAlbum() {
		return c.Sub // "Single • Artista": el tipo sí dice algo
	}
	if i := strings.Index(c.Sub, " • "); i >= 0 {
		return c.Sub[i+len(" • "):]
	}
	return c.Sub
}

// drawYTX pinta la pantalla: las pestañas a la izquierda (como la radio) y
// la lista a la derecha.
func (a *App) drawYTX(dst *ebiten.Image) {
	x := &a.ytx
	th := a.theme
	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()
	x0, top := a.contentX(), topH+8
	tabW := 72
	pickTab := func(i int) {
		x.tab = i
		a.ytxEnter()
	}
	names := make([]string, yxCount)
	for i := range names {
		names[i] = T(ytxTabKeys[i])
	}
	if w >= 320 {
		for i := 0; i < yxCount; i++ {
			y := topH + 8 + i*16
			a.tapZone(margin-3, y-4, tabW, 13, func() { pickTab(i) })
			switch {
			case i == x.tab && x.tabFocus:
				panel(dst, margin-3, y-4, tabW, 13, th.Accent)
				drawTextW(dst, names[i], SmallFace, margin+2, y, tabW-8, th.Bg)
			case i == x.tab:
				panel(dst, margin-3, y-4, tabW, 13, mix(th.Bg2, th.Accent, 0.35))
				drawTextW(dst, names[i], SmallFace, margin+2, y, tabW-8, th.Text)
			default:
				drawTextW(dst, names[i], SmallFace, margin+2, y, tabW-8, th.Dim)
			}
		}
		rect(dst, margin+75, topH+5, 1, h-topH-bottomH-44, withAlpha(th.Dim, 0x40))
	} else if a.input.touch {
		top += a.tabsButton(dst, x0, top, w-x0-margin, names, x.tab, pickTab)
	} else {
		drawText(dst, names[x.tab], SmallFace, x0, top, th.Accent)
		top += 13
	}
	cw := w - x0 - margin
	bottom := h - bottomH - 36
	head := ""
	switch {
	case x.tab == yxCharts && a.country() == "":
		head = T("rd_world")
	case x.tab == yxCharts:
		head = T("rd_country", countryName(a.country()))
	case x.tab == yxMoods && x.mood >= 0 && x.mood < len(x.moods):
		head = "< " + x.moods[x.mood].Title
		a.tapZone(x0-3, top-4, cw+6, 13, func() { a.input.inject(ActBack) })
	}
	if head != "" {
		drawTextW(dst, head, SmallFace, x0, top, cw, th.Accent2)
		top += 12
	}
	msg := ""
	if x.tab == yxMoods && x.mood < 0 {
		const rowH = 11
		n := len(x.moods)
		sel := &x.sel[yxMoods]
		first, off, clip := a.touchList(dst, &x.scr[yxMoods], sel, n, x0-3, top-2, cw+6, bottom-top, rowH, func() {
			x.tabFocus = false
			a.input.inject(ActConfirm)
		})
		for i := 0; i <= (bottom-top)/rowH && first+i < n; i++ {
			y := top + 2 + i*rowH - off
			if first+i == *sel && !x.tabFocus {
				panel(clip, x0-3, y-3, cw+6, rowH, mix(th.Bg2, th.Accent, 0.35))
			}
			drawTextW(clip, x.moods[first+i].Title, SmallFace, x0, y, cw, th.Text)
		}
		a.scrollBar(dst, x0+cw+4, top, bottom-top, first, (bottom-top)/rowH, n)
		if n == 0 {
			msg = T("yx_loading")
			if !x.loading[yxMoods] {
				msg = T("empty")
			}
		}
	} else {
		const rowH = 22
		list, sel, scr := a.ytxList()
		n := len(list)
		rows := max(1, (bottom-top)/rowH)
		first, off, clip := a.touchList(dst, scr, sel, n, x0-3, top-1, cw+6, bottom-top, rowH, func() {
			x.tabFocus = false
			a.input.inject(ActConfirm)
		})
		for i := 0; i <= rows && first+i < n; i++ {
			c := list[first+i]
			y := top + 3 + i*rowH - off
			if first+i == *sel && !x.tabFocus {
				panel(clip, x0-3, y-3, cw+6, rowH-2, mix(th.Bg2, th.Accent, 0.35))
				rect(clip, x0-3, y-3, 2, rowH-2, th.Accent)
			}
			icon := "list"
			if c.IsAlbum() {
				icon = "disc"
			}
			panel(clip, x0-1, y-2, 18, 18, th.Bg2)
			drawIcon(clip, icon, x0+4, y+3, th.Accent)
			tx := x0 + 21
			drawTextW(clip, c.Title, SmallFace, tx, y, cw-(tx-x0), th.Text)
			drawTextW(clip, ytxCardSub(c), SmallFace, tx, y+9, cw-(tx-x0), th.Dim)
		}
		a.scrollBar(dst, x0+cw+4, top, bottom-top, first, rows, n)
		loading := x.loading[x.tab]
		switch {
		case loading:
			msg = T("yx_loading")
		case n == 0 && x.tab == yxRecent:
			msg = T("yx_no_recent")
		case n == 0:
			msg = T("empty")
		}
	}
	if msg != "" {
		drawTextW(dst, msg, SmallFace, x0+max(0, (cw-textWidth(msg, SmallFace))/2), top+30, cw, th.Dim)
	}
	a.drawMiniPlayer(dst)
	a.drawTopBar(dst, T("scr_ytm")+" · "+names[x.tab])
	hints := []hint{{"A", T("h_open")}, {"SEL", T("h_menu")}}
	if x.tab == yxCharts {
		hints = []hint{{"A", T("h_open")}, {"START", T("rd_country_item")}, {"SEL", T("h_menu")}}
	}
	a.drawHints(dst, hints)
}
