package live

import (
	"bytes"
	"encoding/binary"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/Eyevinn/mp4ff/mp4"
	"github.com/grafov/m3u8"
)

// ec-3 alone includes plain Dolby Digital Plus. A playlist must advertise
// Atmos or JOC and the init segment must also contain a JOC extension.
var audioAttrs = regexp.MustCompile(`(?:^|,)([A-Z0-9-]+)=("[^"]*"|[^,]*)`)
var atmosGroup = regexp.MustCompile(`(?i)(?:^|[-_.])(?:atmos|joc)(?:[-_.]|$)`)

func spatialRenditions(location string, body []byte) []rendition {
	base, err := url.Parse(location)
	if err != nil {
		return nil
	}
	pl, kind, err := m3u8.DecodeFrom(bytes.NewReader(body), true)
	if err != nil || kind != m3u8.MASTER {
		return nil
	}
	groups := map[string]string{}
	for _, line := range strings.Split(string(body), "\n") {
		attr, ok := strings.CutPrefix(strings.TrimSpace(line), "#EXT-X-MEDIA:")
		if !ok {
			continue
		}
		a := map[string]string{}
		for _, v := range audioAttrs.FindAllStringSubmatch(attr, -1) {
			a[v[1]] = strings.Trim(v[2], `"`)
		}
		group := a["GROUP-ID"]
		if group != "" && a["TYPE"] == "AUDIO" && (strings.HasSuffix(strings.ToUpper(a["CHANNELS"]), "/JOC") || atmosGroup.MatchString(group)) {
			if _, ok := groups[group]; !ok || a["DEFAULT"] == "YES" {
				groups[group] = a["URI"]
			}
		}
	}
	var choices []rendition
	seen := map[string]bool{}
	for _, v := range pl.(*m3u8.MasterPlaylist).Variants {
		if v == nil || !strings.EqualFold(strings.TrimSpace(v.Codecs), "ec-3") {
			continue
		}
		uri, explicit := groups[v.Audio]
		if !explicit && !atmosGroup.MatchString(v.Audio) {
			continue
		}
		if uri == "" {
			uri = v.URI
		}
		target, e := resolveAudio(base, uri)
		if e != nil || seen[target] {
			continue
		}
		seen[target] = true
		choices = append(choices, rendition{url: target, atmos: true, bandwidth: v.Bandwidth})
	}
	sort.SliceStable(choices, func(i, j int) bool { return choices[i].bandwidth > choices[j].bandwidth })
	return choices
}

// An encrypted audio sample entry still carries its codec configuration.
// Decode only the bounded EC3SpecificBox, never URL or account metadata.
func readJOC(init []byte) (rate, kbps int) {
	if !bytes.Contains(init, []byte("ec-3")) {
		return 0, 0
	}
	for pos := 4; pos+4 <= len(init); {
		idx := bytes.Index(init[pos:], []byte("dec3"))
		if idx < 0 {
			break
		}
		off := pos + idx - 4
		pos = off + 8
		size := int(binary.BigEndian.Uint32(init[off:]))
		if size < 15 || size > 256 || size > len(init)-off {
			continue
		}
		box, e := mp4.DecodeBox(0, bytes.NewReader(init[off:off+size]))
		d, ok := box.(*mp4.Dec3Box)
		if !ok || e != nil || len(d.EC3Subs) == 0 || d.JOCComplexity == 0 {
			continue
		}
		hz := [4]int{48000, 44100, 32000, 0}[d.EC3Subs[0].FSCod]
		if hz > 0 {
			return hz, int(d.DataRate)
		}
	}
	return 0, 0
}
