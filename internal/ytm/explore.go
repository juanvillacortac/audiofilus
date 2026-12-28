package ytm

import (
	"context"
	"strings"
)

// Lo que YouTube Music enseña sin buscar nada (su pestaña Explorar): las
// novedades, las listas de éxitos de un país y las listas de cada género o
// estado de ánimo. Son las mismas páginas que pide la web, sin sesión, así
// que no dependen de quién escucha: lo de "para ti" no está.

// Card es un álbum o una lista de una de esas páginas.
type Card struct {
	ID    string // "MPREb_..." un álbum; "VL..." una lista
	Title string
	Sub   string // lo que va debajo: "Single • Artista", o los artistas de la lista
	Thumb string
}

// IsAlbum dice si la tarjeta es un álbum (si no, es una lista).
func (c Card) IsAlbum() bool { return strings.HasPrefix(c.ID, "MPRE") }

// Album es la tarjeta como álbum: el artista sale de "Álbum • Artista".
func (c Card) Album() Album {
	artist := c.Sub
	if parts := strings.Split(c.Sub, " • "); len(parts) >= 2 {
		artist = strings.Join(parts[1:], " • ")
	}
	return Album{ID: c.ID, Title: c.Title, Artist: artist, Thumb: c.Thumb}
}

// Playlist es la tarjeta como lista.
func (c Card) Playlist() Playlist {
	return Playlist{ID: c.ID, Title: c.Title, Author: c.Sub, Thumb: c.Thumb}
}

// Mood es un género o un estado de ánimo de la página de géneros.
type Mood struct {
	Title  string
	Params string // lo que pide su página
}

// NewReleases son los álbumes y singles nuevos (los vídeos de esa página no:
// no son álbumes ni listas).
func NewReleases(ctx context.Context, hl, gl string) ([]Card, error) {
	return cards(ctx, map[string]any{"browseId": "FEmusic_new_releases"}, hl, gl)
}

// Charts son las listas de éxitos de un país (código ISO, "US"); con gl
// vacío, las de todo el mundo.
func Charts(ctx context.Context, hl, gl string) ([]Card, error) {
	payload := map[string]any{"browseId": "FEmusic_charts"}
	if gl != "" {
		payload["formData"] = map[string]any{"selectedValues": []string{gl}}
	}
	return cards(ctx, payload, hl, gl)
}

// Moods son los géneros y estados de ánimo, en el orden de la web.
func Moods(ctx context.Context, hl, gl string) ([]Mood, error) {
	doc, err := callIn(ctx, browseURL, map[string]any{"browseId": "FEmusic_moods_and_genres"}, hl, gl)
	if err != nil {
		return nil, err
	}
	var out []Mood
	walkKey(doc, "musicNavigationButtonRenderer", func(r map[string]any) {
		m := Mood{Title: runsText(get(r, "buttonText", "runs")), Params: str(get(r, "clickCommand", "browseEndpoint", "params"))}
		if m.Title != "" && m.Params != "" {
			out = append(out, m)
		}
	})
	return out, nil
}

// MoodLists son las listas y álbumes de un género.
func MoodLists(ctx context.Context, m Mood, hl, gl string) ([]Card, error) {
	return cards(ctx, map[string]any{"browseId": "FEmusic_moods_and_genres_category", "params": m.Params}, hl, gl)
}

// cards pide una página y devuelve sus álbumes y listas, sin repetir (la
// misma lista puede salir en dos estantes).
func cards(ctx context.Context, payload map[string]any, hl, gl string) ([]Card, error) {
	doc, err := callIn(ctx, browseURL, payload, hl, gl)
	if err != nil {
		return nil, err
	}
	return parseCards(doc), nil
}

// parseCards saca las tarjetas de una página ya pedida.
func parseCards(doc any) []Card {
	var out []Card
	seen := map[string]bool{}
	walkKey(doc, "musicTwoRowItemRenderer", func(r map[string]any) {
		c := Card{
			ID:    str(get(r, "navigationEndpoint", "browseEndpoint", "browseId")),
			Title: runsText(get(r, "title", "runs")),
			Sub:   runsText(get(r, "subtitle", "runs")),
			Thumb: lastThumb(get(r, "thumbnailRenderer", "musicThumbnailRenderer", "thumbnail", "thumbnails")),
		}
		if c.Title == "" || seen[c.ID] || !c.IsAlbum() && !strings.HasPrefix(c.ID, "VL") {
			return // vídeos, artistas, pódcasts
		}
		seen[c.ID] = true
		out = append(out, c)
	})
	return out
}
