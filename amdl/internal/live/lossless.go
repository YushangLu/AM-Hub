package live

import (
	"bytes"
	"context"
	"errors"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	fp "amdl/internal/fairplay-rip"
	"amdl/internal/wrapper"
	"github.com/grafov/m3u8"
)

type segmentedAudio struct {
	atmos      bool
	kbps       int
	server, id string
	rate, bits int
	segments   []*m3u8.MediaSegment
}
type rendition struct {
	url       string
	hz, bits  int
	atmos     bool
	bandwidth uint32
}

var groupPattern = regexp.MustCompile(`^(?:audio-)?alac-(?:stereo-)?([0-9]+)-([0-9]+)$`)

func resolveAudio(base *url.URL, uri string) (string, error) {
	if uri == "" {
		return "", invalid
	}
	u, e := base.Parse(uri)
	if e != nil || !valid(u.String()) || (u.Scheme == "http" && u.Host != base.Host) {
		return "", invalid
	}
	return u.String(), nil
}

func renditions(location string, b []byte, limit int) ([]rendition, error) {
	base, e := url.Parse(location)
	if e != nil {
		return nil, invalid
	}
	pl, kind, e := m3u8.DecodeFrom(bytes.NewReader(b), true)
	if e != nil || kind != m3u8.MASTER {
		return nil, invalid
	}
	var choices []rendition
	seen := map[string]bool{}
	for _, v := range pl.(*m3u8.MasterPlaylist).Variants {
		if v == nil || !strings.EqualFold(strings.TrimSpace(v.Codecs), "alac") {
			continue
		}
		m := groupPattern.FindStringSubmatch(strings.ToLower(v.Audio))
		if m == nil {
			continue
		}
		hz, _ := strconv.Atoi(m[1])
		bits, _ := strconv.Atoi(m[2])
		if hz < 8000 || hz > limit || (bits != 16 && bits != 24) {
			continue
		}
		target, e := resolveAudio(base, v.URI)
		if e == nil && !seen[target] {
			seen[target] = true
			choices = append(choices, rendition{url: target, hz: hz, bits: bits})
		}
	}
	sort.SliceStable(choices, func(i, j int) bool {
		a, b := choices[i], choices[j]
		if a.hz != b.hz {
			return a.hz > b.hz
		}
		return a.bits > b.bits
	})
	if len(choices) == 0 {
		return nil, startupError(30)
	}
	return choices, nil
}

func segmentedTrack(ctx context.Context, server, id string, v rendition) (*track, error) {
	b, e := small(ctx, chunk{resource: v.url})
	if e != nil {
		return nil, startupError(22)
	}
	pl, e := fp.MediaPlaylist(bytes.NewReader(b))
	if e != nil {
		return nil, startupError(23)
	}
	base, e := url.Parse(v.url)
	if e != nil {
		return nil, invalid
	}
	l := &segmentedAudio{atmos: v.atmos, server: server, id: id, rate: v.hz, bits: v.bits}
	t := &track{segmented: l}
	var clock float64
	var prev chunk
	active := pl.Key
	for _, seg := range pl.Segments {
		if seg == nil {
			continue
		}
		if seg.Duration <= 0 || math.IsNaN(seg.Duration) || math.IsInf(seg.Duration, 0) || seg.Limit < 0 || seg.Offset < 0 {
			return nil, invalid
		}
		loc, e := resolveAudio(base, seg.URI)
		if e != nil {
			return nil, e
		}
		c := chunk{resource: loc, offset: seg.Offset, size: seg.Limit, at: clock}
		if c.size > 0 && c.offset == 0 && prev.resource == loc && prev.size > 0 {
			c.offset = prev.offset + prev.size
		}
		if seg.Key != nil {
			active = seg.Key
		}
		// Starting a new decoder at a random segment needs that segment's
		// effective playlist attributes, including those inherited on seek.
		seg.Key = active
		l.segments = append(l.segments, seg)
		t.parts = append(t.parts, c)
		prev = c
		clock += seg.Duration
	}
	if len(t.parts) == 0 {
		return nil, invalid
	}
	first := t.parts[0]
	if pl.Map != nil {
		loc, e := resolveAudio(base, pl.Map.URI)
		if e != nil {
			return nil, e
		}
		t.header = chunk{resource: loc, offset: pl.Map.Offset, size: pl.Map.Limit}
	} else if first.offset > 0 {
		t.header = chunk{resource: first.resource, size: first.offset}
	} else {
		return nil, startupError(25)
	}
	if t.header.size == 0 && first.resource == t.header.resource {
		if first.offset <= 0 {
			return nil, startupError(25)
		}
		t.header.size = first.offset - t.header.offset
	}
	t.init, e = small(ctx, t.header)
	if e != nil {
		return nil, startupError(26)
	}
	if v.atmos {
		l.rate, l.kbps = readJOC(t.init)
		if l.rate == 0 {
			return nil, startupError(23)
		}
	} else if len(t.init) < 16 || !bytes.Contains(t.init, []byte("alac")) {
		return nil, startupError(23)
	}
	return t, nil
}

// A zero ceiling preserves AAC. The caller uses a negative ceiling for
// lossless-only playback. Never treat a denied request as a quality fallback.
func selectStream(ctx context.Context, server, id string, ceiling int) (*track, error) {
	return chooseStream(ctx, server, id, ceiling, false)
}

func chooseStream(ctx context.Context, server, id string, ceiling int, atmos bool) (*track, error) {
	if atmos {
		ceiling = 48000
	}
	if ceiling == 0 {
		return prepare(ctx, server, id)
	}
	strict := ceiling < 0
	if strict {
		ceiling = -ceiling
	}
	location, err := wrapper.GetM3U8(server, id)
	if err != nil {
		if strict && (strings.Contains(err.Error(), "code=404") || strings.Contains(err.Error(), "returned 404")) {
			return nil, startupError(30)
		}
		for _, code := range []string{"401", "403", "429"} {
			if strings.Contains(err.Error(), "code="+code) || strings.Contains(err.Error(), "returned "+code) {
				if code == "429" {
					return nil, startupError(29)
				}
				return nil, startupError(27)
			}
		}
	}
	var options []rendition
	if err == nil && location != "" {
		var body []byte
		body, err = small(ctx, chunk{resource: location})
		if err == nil {
			options, err = renditions(location, body, ceiling)
			if atmos {
				spatial := spatialRenditions(location, body)
				options = append(spatial[:min(4, len(spatial))], options...)
			}
		}
	}
	for i, option := range options {
		if i >= 12 || ctx.Err() != nil {
			break
		}
		var t *track
		t, err = segmentedTrack(ctx, server, id, option)
		if err == nil {
			t.fallback = atmos && !option.atmos
			return t, nil
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if strict {
		var se startupError
		if errors.As(err, &se) {
			return nil, se
		}
		if err != nil {
			return nil, startupError(31)
		}
		return nil, startupError(30)
	}
	t, e := prepare(ctx, server, id)
	if t != nil {
		t.fallback = true
	}
	return t, e
}
