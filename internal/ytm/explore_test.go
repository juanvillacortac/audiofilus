package ytm

import (
	"encoding/json"
	"testing"
)

// TestParseCards comprueba que de una página salen álbumes y listas, sin
// repetir, y no vídeos ni artistas; y que el artista de un álbum sale de
// "Single • Artista".
func TestParseCards(t *testing.T) {
	item := func(id, title, sub string) map[string]any {
		return map[string]any{"musicTwoRowItemRenderer": map[string]any{
			"navigationEndpoint": map[string]any{"browseEndpoint": map[string]any{"browseId": id}},
			"title":              map[string]any{"runs": []any{map[string]any{"text": title}}},
			"subtitle":           map[string]any{"runs": []any{map[string]any{"text": sub}}},
		}}
	}
	page := map[string]any{"contents": []any{
		item("MPREb_a", "Disco", "Single • Ana, Bea"),
		item("VLPLx", "Top 100", "Chart"),
		item("VLPLx", "Top 100", "Chart"), // en otro estante
		item("UCartist", "Artista", "2 M"),
		map[string]any{"musicTwoRowItemRenderer": map[string]any{"title": map[string]any{"runs": []any{map[string]any{"text": "Vídeo"}}}}},
	}}
	b, _ := json.Marshal(page)
	var doc any
	_ = json.Unmarshal(b, &doc)
	got := parseCards(doc)
	if len(got) != 2 || !got[0].IsAlbum() || got[1].IsAlbum() {
		t.Fatalf("got %+v", got)
	}
	if al := got[0].Album(); al.Artist != "Ana, Bea" || al.Title != "Disco" {
		t.Errorf("album %+v", al)
	}
	if pl := got[1].Playlist(); pl.ID != "VLPLx" {
		t.Errorf("playlist %+v", pl)
	}
}
