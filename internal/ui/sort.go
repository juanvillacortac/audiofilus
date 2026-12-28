package ui

import (
	"cmp"
	"slices"
)

// El orden de las secciones de la biblioteca: Canciones, Álbumes y Artistas
// se pueden ver por título, por año, por lo último que llegó o por lo que
// más se escucha, además del orden de siempre (por artista; los artistas,
// por nombre). Se elige con Start sobre la sección (en la columna de las
// secciones) o desde el menú Start de la lista, y se guarda por sección en
// ui.lib_sort. Se ordena una copia al armar la vista: lib.Albums y lib.Songs
// no se tocan (de lib.Albums salen los artistas y las búsquedas).
//
// Las fechas son las del archivo (songMeta.added) y el año, el de la
// etiqueta; las escuchas salen del historial (a.listens). En un servidor no
// hay fechas: ese orden deja las cosas como estaban.

// sortModes son los órdenes de cada sección; el primero ("") es el de
// siempre.
var sortModes = map[int][]string{
	tabSongs:   {"", "title", "added", "plays"},
	tabAlbums:  {"", "title", "year", "added"},
	tabArtists: {"", "plays", "songs"},
}

// libSort es el orden elegido para la sección tab ("" si es el de siempre o
// si el guardado ya no existe).
func (a *App) libSort(tab int) string {
	mode := a.cfg.UI.LibSort[tabIDs[tab]]
	if !slices.Contains(sortModes[tab], mode) {
		return ""
	}
	return mode
}

// sortLabel es el nombre de un orden en la sección tab.
func sortLabel(tab int, mode string) string {
	if mode == "" {
		if tab == tabArtists {
			return T("sort_name")
		}
		return T("sort_artist")
	}
	return T("sort_" + mode)
}

// sortItem es la entrada "Ordenar por" del menú de una lista, con el orden
// que tiene.
func (a *App) sortItem(tab int) menuItem {
	return menuItem{label: T("sort_by"), icon: "list",
		value: func() string { return sortLabel(tab, a.libSort(tab)) },
		do:    func() { a.openSortMenu(tab, a.menu) }}
}

// openSortMenu es el menú con los órdenes de la sección tab: elegir uno lo
// guarda y vuelve a armar la sección.
func (a *App) openSortMenu(tab int, parent *menu) {
	m := &menu{title: T("sort_by"), subtitle: tabs()[tab], parent: parent}
	for _, mode := range sortModes[tab] {
		m.items = append(m.items, menuItem{label: sortLabel(tab, mode), icon: "list", close: true,
			active: func() bool { return a.libSort(tab) == mode },
			do: func() {
				if a.cfg.UI.LibSort == nil {
					a.cfg.UI.LibSort = map[string]string{}
				}
				if mode == "" {
					delete(a.cfg.UI.LibSort, tabIDs[tab])
				} else {
					a.cfg.UI.LibSort[tabIDs[tab]] = mode
				}
				a.saveConfig()
				a.stacks[tab] = nil // se vuelve a armar en el orden nuevo
			}})
	}
	a.menu = m
}

// plays son las veces que se escuchó cada canción (por ruta), del historial.
func (a *App) plays() map[string]int {
	n := map[string]int{}
	for _, l := range a.listens() {
		n[l.Path]++
	}
	return n
}

// sortSongs ordena una copia de songs según mode. Los empates quedan como
// estaban (orden estable).
func (a *App) sortSongs(songs []Song, mode string) []Song {
	if mode == "" || len(songs) < 2 {
		return songs
	}
	out := slices.Clone(songs)
	switch mode {
	case "title":
		keys := make(map[string]string, len(out))
		for _, s := range out {
			keys[s.Path] = fold(s.Title)
		}
		slices.SortStableFunc(out, func(x, y Song) int { return cmp.Compare(keys[x.Path], keys[y.Path]) })
	case "added":
		meta := a.lib.meta
		slices.SortStableFunc(out, func(x, y Song) int { return cmp.Compare(meta[y.Path].added, meta[x.Path].added) })
	case "plays":
		n := a.plays()
		slices.SortStableFunc(out, func(x, y Song) int { return cmp.Compare(n[y.Path], n[x.Path]) })
	}
	return out
}

// sortAlbums ordena una copia de albums según mode. El año y la fecha de un
// álbum son los más nuevos de sus canciones (uno al que se le añadió una
// canción sube).
func (a *App) sortAlbums(albums []*Album, mode string) []*Album {
	if mode == "" || len(albums) < 2 {
		return albums
	}
	out := slices.Clone(albums)
	newest := func(al *Album, of func(songMeta) int64) int64 {
		var v int64
		for _, s := range al.Songs {
			v = max(v, of(a.lib.meta[s.Path]))
		}
		return v
	}
	key := map[*Album]int64{}
	switch mode {
	case "title":
		titles := make(map[*Album]string, len(out))
		for _, al := range out {
			titles[al] = fold(al.Title)
		}
		slices.SortStableFunc(out, func(x, y *Album) int { return cmp.Compare(titles[x], titles[y]) })
		return out
	case "year":
		for _, al := range out {
			key[al] = newest(al, func(m songMeta) int64 { return int64(m.year) })
		}
	case "added":
		for _, al := range out {
			key[al] = newest(al, func(m songMeta) int64 { return m.added })
		}
	}
	slices.SortStableFunc(out, func(x, y *Album) int { return cmp.Compare(key[y], key[x]) })
	return out
}

// sortArtists ordena una copia de artists según mode: por las escuchas de
// todas sus canciones (el historial guarda la ruta, así cuentan también las
// de los discos donde sale de invitado) o por cuántas canciones tiene.
func (a *App) sortArtists(artists []*Artist, mode string) []*Artist {
	if mode == "" || len(artists) < 2 {
		return artists
	}
	out := slices.Clone(artists)
	key := make(map[*Artist]int, len(out))
	switch mode {
	case "plays":
		n := a.plays()
		for _, ar := range out {
			for _, s := range ar.AllSongs() {
				key[ar] += n[s.Path]
			}
		}
	case "songs":
		for _, ar := range out {
			key[ar] = ar.Songs
		}
	}
	slices.SortStableFunc(out, func(x, y *Artist) int { return cmp.Compare(key[y], key[x]) })
	return out
}
