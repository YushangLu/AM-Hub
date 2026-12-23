package player

import (
	"reflect"
	"testing"
)

func TestLyricCues(t *testing.T) {
	rows := parseLRC("[offset:50]\n[00:01.00]<00:01.00>青<00:01.30>空<00:02.00>\n[00:01.00]blue sky\n[00:03]下一行")
	if len(rows) != 2 || rows[0].Text != "青空  /  blue sky" || len(rows[0].Cues) != 3 || rows[0].Cues[1].Rune != 1 || rows[0].Cues[1].At != 1.35 {
		t.Fatalf("enhanced LRC %+v", rows)
	}
	data, err := encodeLRC(rows)
	if err != nil {
		t.Fatal(err)
	}
	again := parseLRC(string(data))
	if !reflect.DeepEqual(rows, again) {
		t.Fatalf("lost cues on save %s: %+v", data, again)
	}
	spans := parseTTML("<tt><body><p begin=\"1s\"><span begin=\"1s\" end=\"1.5s\">白</span><span begin=\"1.5s\" end=\"2s\">夜</span></p></body></tt>")
	if len(spans) != 1 || spans[0].Text != "白夜" || !reflect.DeepEqual(spans[0].Cues, []Cue{{0, 1}, {1, 1.5}, {2, 2}}) {
		t.Fatalf("TTML cues %+v", spans)
	}
	plain := parseLRC("[00:01]Before\n[00:02]After")
	if len(plain) != 2 || len(plain[0].Cues) > 0 {
		t.Fatalf("plain LRC %+v", plain)
	}
}
