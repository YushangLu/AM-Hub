package catalog

import "testing"

func TestArtworkFallbacks(t *testing.T) {
	var a attrs
	a.Artwork.URL = "https://bad.invalid/x.jpg"
	a.EditorialArtwork.StandardSquare.URL = "https://is1-ssl.mzstatic.com/a/%7Bw%7dx%7bh%7D{c}.{f}?l=en"
	const want = "https://is1-ssl.mzstatic.com/a/640x640bb.jpg?l=en"
	if got := a.cover(); got != want {
		t.Fatal(got)
	}
	r := resource{ID: "i.test", Type: "library-artists", Attributes: a, Relationships: map[string]section{
		"catalog": {Data: []resource{{ID: "123", Type: "artists"}}},
	}}
	card, ok := r.card("us")
	if !ok || card.ID != "123" || card.Cover != want {
		t.Fatalf("lost library portrait: %+v", card)
	}
}
