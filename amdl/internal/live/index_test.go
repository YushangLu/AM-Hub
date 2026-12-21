package live

import (
	rip "amdl/internal/widevine-rip"
	"bytes"
	"context"
	"github.com/itouakirai/mp4ff/mp4"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIndex(t *testing.T) {
	c := &track{single: true, header: chunk{resource: "track"}}
	r := &indexReader{source: c}
	index := &mp4.SidxBox{Timescale: 48000, FirstOffset: 5, SidxRefs: []mp4.SidxRef{{ReferencedSize: 90, SubSegmentDuration: 96000}, {ReferencedSize: 30, SubSegmentDuration: 48000}}}
	var b bytes.Buffer
	b.Write([]byte{0, 0, 0, 8, 'f', 't', 'y', 'p'})
	if e := index.Encode(&b); e != nil {
		t.Fatal(e)
	}
	for _, v := range b.Bytes() {
		r.Write([]byte{v})
	}
	got := c.index.Load()
	if got == nil || len(got.init) != 8 || len(got.parts) != 2 {
		t.Fatal(got)
	}
	j, d := got.start(2.5)
	if j != 1 || d != .5 || got.parts[j].offset != int64(b.Len()+5+90) {
		t.Fatal(j, d, got.parts)
	}
}
func TestParts(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(r.URL.Path)) }))
	defer s.Close()
	track, e := timeline([]byte("#EXTM3U\n#EXT-X-TARGETDURATION:4\n#EXT-X-MAP:URI=\"init.mp4\"\n#EXTINF:3.5,\na.m4s\n#EXTINF:1.2,\nb.m4s\n#EXT-X-ENDLIST\n"), rip.Stream{URLs: []string{s.URL + "/init.mp4", s.URL + "/a", s.URL + "/b"}})
	if e != nil {
		t.Fatal(e)
	}
	track.init = []byte("init")
	buf := new(bytes.Buffer)
	j, d := track.start(3.75)
	if j != 1 || d != .25 {
		t.Fatal(j, d)
	}
	if e = track.copyMedia(context.Background(), buf, j); e != nil || buf.String() != "init/b" {
		t.Fatal(e, buf)
	}
}
