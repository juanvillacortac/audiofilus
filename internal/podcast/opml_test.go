package podcast

import (
	"strings"
	"testing"
)

// TestParseOPMLNested comprueba que los feeds anidados dentro de categorías
// salen todos, y que "title" gana sobre "text" y que "xmlURL" (en mayúsculas)
// también se reconoce.
func TestParseOPMLNested(t *testing.T) {
	const doc = `<?xml version="1.0" encoding="UTF-8"?>
<opml version="2.0"><body>
<outline text="Tecnología">
  <outline text="A" xmlUrl="https://a.example/feed.xml"/>
  <outline text="B" title="Bee" xmlURL="https://b.example/rss"/>
</outline>
<outline text="C" xmlUrl="https://c.example/f"/>
</body></opml>`
	shows, err := ParseOPML(strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	if len(shows) != 3 {
		t.Fatalf("got %d shows, want 3: %+v", len(shows), shows)
	}
	if shows[0].Title != "A" || shows[0].Feed != "https://a.example/feed.xml" {
		t.Errorf("shows[0] = %+v, want A / https://a.example/feed.xml", shows[0])
	}
	if shows[1].Title != "Bee" || shows[1].Feed != "https://b.example/rss" {
		t.Errorf("shows[1] = %+v, want Bee (title over text) / https://b.example/rss", shows[1])
	}
	if shows[2].Title != "C" {
		t.Errorf("shows[2].Title = %q, want C", shows[2].Title)
	}
}

// TestParseOPMLFilters comprueba que se saltan los outline sin xmlUrl, los que
// no son http(s) y las direcciones repetidas.
func TestParseOPMLFilters(t *testing.T) {
	const doc = `<opml version="2.0"><body>
<outline text="grupo"><outline text="sin url"/></outline>
<outline text="ftp" xmlUrl="ftp://x/f"/>
<outline text="uno" xmlUrl="https://x/1"/>
<outline text="otra vez" xmlUrl="https://x/1"/>
<outline text="http" xmlUrl="http://x/2"/>
</body></opml>`
	shows, err := ParseOPML(strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	if len(shows) != 2 || shows[0].Feed != "https://x/1" || shows[0].Title != "uno" || shows[1].Feed != "http://x/2" {
		t.Fatalf("got %+v, want [uno https://x/1, http http://x/2]", shows)
	}
}

// TestParseOPMLLenient comprueba que se lee un OPML descuidado, como los que
// se escriben a mano: con un "&" sin escapar en la dirección, con espacios
// alrededor y con una codificación declarada que no es UTF-8.
func TestParseOPMLLenient(t *testing.T) {
	const doc = `<?xml version="1.0" encoding="ISO-8859-1"?>
<opml version="1.0"><body>
<outline text="Con ampersand" xmlUrl=" https://x.example/feed?a=1&b=2 "/>
</body></opml>`
	shows, err := ParseOPML(strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	if len(shows) != 1 || shows[0].Feed != "https://x.example/feed?a=1&b=2" {
		t.Fatalf("got %+v, want one show with feed https://x.example/feed?a=1&b=2", shows)
	}
}

// TestParseOPMLEmpty comprueba que un OPML sin ningún feed da error.
func TestParseOPMLEmpty(t *testing.T) {
	if _, err := ParseOPML(strings.NewReader(`<opml version="2.0"><body><outline text="vacío"/></body></opml>`)); err == nil {
		t.Fatal("err = nil, want an error for an OPML without feeds")
	}
}

// TestParseOPMLBroken comprueba que un XML que no es OPML da error de parseo.
func TestParseOPMLBroken(t *testing.T) {
	if _, err := ParseOPML(strings.NewReader(`<opml version="2.0"><body><outline`)); err == nil {
		t.Fatal("err = nil, want a parse error")
	}
}

// TestOPMLRoundTrip comprueba que lo que se exporta se vuelve a leer igual,
// con los caracteres especiales del título escapados.
func TestOPMLRoundTrip(t *testing.T) {
	in := []Show{
		{Title: `Tom & "Jerry" <show>`, Feed: "https://x.example/a?b=1&c=2"},
		{Title: "Otro", Feed: "https://y.example/f"},
	}
	var sb strings.Builder
	if err := WriteOPML(&sb, in); err != nil {
		t.Fatal(err)
	}
	out, err := ParseOPML(strings.NewReader(sb.String()))
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != len(in) {
		t.Fatalf("got %d shows, want %d", len(out), len(in))
	}
	for i := range in {
		if out[i].Title != in[i].Title || out[i].Feed != in[i].Feed {
			t.Errorf("out[%d] = %+v, want %+v", i, out[i], in[i])
		}
	}
}
