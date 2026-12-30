package podcast

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"time"
)

// ParseOPML lee un OPML (las suscripciones que exportan otros reproductores) y
// devuelve los podcasts que trae: cada <outline> con xmlUrl, a cualquier
// profundidad, porque los reproductores anidan los feeds dentro de categorías.
// Los nombres de los atributos no distinguen mayúsculas (algunos ponen
// "xmlURL"). Solo se quedan las direcciones http(s) y no se repiten. Un
// archivo sin ningún feed da error. Se lee con la misma manga ancha que los
// RSS (Fetch): un "&" sin escapar en una dirección o una codificación
// declarada que no es UTF-8 no lo tiran.
func ParseOPML(r io.Reader) ([]Show, error) {
	d := xml.NewDecoder(r)
	d.Strict = false
	d.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	var shows []Show
	seen := map[string]bool{}
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		start, ok := tok.(xml.StartElement)
		if !ok || start.Name.Local != "outline" {
			continue
		}
		var text, title, feed string
		for _, a := range start.Attr {
			switch strings.ToLower(a.Name.Local) {
			case "text":
				text = a.Value
			case "title":
				title = a.Value
			case "xmlurl":
				feed = strings.TrimSpace(a.Value)
			}
		}
		if feed == "" || seen[feed] || !(strings.HasPrefix(feed, "http://") || strings.HasPrefix(feed, "https://")) {
			continue
		}
		seen[feed] = true
		if title == "" {
			title = text
		}
		shows = append(shows, Show{Title: title, Feed: feed})
	}
	if len(shows) == 0 {
		return nil, errors.New("no podcasts in the OPML file")
	}
	return shows, nil
}

// opmlOutline es un <outline> de RSS al escribir un OPML. El nombre va en
// text y en title: unos reproductores leen uno y otros el otro.
type opmlOutline struct {
	Text   string `xml:"text,attr"`
	Title  string `xml:"title,attr"`
	Type   string `xml:"type,attr"`
	XMLURL string `xml:"xmlUrl,attr"`
}

// opmlOut es la estructura de un OPML para escribir.
type opmlOut struct {
	XMLName xml.Name `xml:"opml"`
	Version string   `xml:"version,attr"`
	Head    struct {
		Title       string `xml:"title"`
		DateCreated string `xml:"dateCreated"`
	} `xml:"head"`
	Body struct {
		Outlines []opmlOutline `xml:"outline"`
	} `xml:"body"`
}

// WriteOPML escribe shows como un OPML 2.0, para llevar las suscripciones a
// otro reproductor.
func WriteOPML(w io.Writer, shows []Show) error {
	var o opmlOut
	o.Version = "2.0"
	o.Head.Title = "Audiofilus podcasts"
	o.Head.DateCreated = time.Now().Format(time.RFC1123Z) // RFC 822 con el año entero
	for _, s := range shows {
		o.Body.Outlines = append(o.Body.Outlines, opmlOutline{Text: s.Title, Title: s.Title, Type: "rss", XMLURL: s.Feed})
	}
	b, err := xml.MarshalIndent(o, "", "  ")
	if err != nil {
		return err
	}
	if _, err := w.Write(append([]byte(xml.Header), b...)); err != nil {
		return err
	}
	_, err = w.Write([]byte("\n"))
	return err
}
