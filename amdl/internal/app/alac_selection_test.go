package app

import (
	"amdl/internal/config"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestALACPriorityAndFallback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "#EXTM3U")
		add := func(codec, group, path string, bw int) {
			fmt.Fprintf(w, "#EXT-X-STREAM-INF:BANDWIDTH=%d,AVERAGE-BANDWIDTH=%d,CODECS=\"%s\",AUDIO=\"%s\"\n%s.m3u8\n", bw, bw, codec, group, path)
		}
		add("mp4a.40.2", "audio-stereo-256", "aac", 9900000)
		add("alac", "bad", "unknown", 8500000)
		switch r.URL.Path {
		case "/hi":
			add("alac", "audio-alac-stereo-96000-16", "96low", 7600000)
			add("alac", "audio-alac-stereo-96000-24", "96", 3200000)
			add("alac", "audio-alac-stereo-192000-24", "192", 4200000)
			add("alac", "audio-alac-stereo-88200-24", "88", 5000000)
		case "/album24":
			add("alac", "audio-alac-stereo-44100-16", "cd16", 5100000)
			add("alac", "audio-alac-stereo-44100-24", "cd24", 1200000)
		case "/alt":
			add("ALAC", "audio-alac-44100-24", "other24", 1100000)
		case "/cd":
			add("alac", "audio-alac-stereo-44100-16", "44", 6000000)
		case "/standard":
			add("alac", "audio-alac-stereo-48000-24", "48", 7200000)
		}
	}))
	defer server.Close()
	r := NewRunner(config.ConfigSet{})
	for _, tc := range []struct {
		cap                    int
		main, second, expected string
	}{
		{192000, "/album24", "/aac", "cd24"}, {96000, "/cd", "/album24", "cd24"},
		{48000, "/album24", "/cd", "cd24"}, {192000, "/alt", "/cd", "other24"},
		{192000, "/hi", "/standard", "192"}, {96000, "/hi", "/standard", "96"}, {48000, "/hi", "/cd", "44"},
		{96000, "/cd", "/standard", "48"}, {192000, "/cd", "/cd", "44"}, {192000, "/aac", "/standard", "48"},
		{96000, "/standard", "/hi", "96"}, {0, "/hi", "/cd", "192"}, {96000, "/aac", "/aac", ""}, {48000, "/hi", "/aac", ""},
	} {
		r.Config.Media.AlacMax = tc.cap
		got, _, err := r.extractMedia(server.URL+tc.main, false, server.URL+tc.second)
		if tc.expected == "" {
			if err != errNoALAC || got != "" {
				t.Fatalf("%+v: wanted no ALAC, got %q, %v", tc, got, err)
			}
		} else if err != nil || got != server.URL+"/"+tc.expected+".m3u8" {
			t.Fatalf("%+v: got %q, %v", tc, got, err)
		}
	}
}
