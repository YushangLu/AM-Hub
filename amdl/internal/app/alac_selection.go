package app

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Audio group names carry the source sample rate and bit depth.
// Lossless bitrate varies with the music and is not a quality ranking.
var alacGroup = regexp.MustCompile("^(?:audio-)?alac-(?:stereo-)?([0-9]+)-([0-9]+)$")
var errNoALAC = errors.New("AMDL_NO_ALAC_IN_RANGE")

func bestALAC(limit int, sources ...string) (string, string, error) {
	if limit == 0 {
		limit = 192000
	}
	var bestHz, bestBits int
	var best string
	var failed error
	seen := map[string]bool{}
	for _, source := range sources {
		if source == "" || seen[source] {
			continue
		}
		seen[source] = true
		base, master, err := readMaster(source)
		if err != nil {
			failed = err
			continue
		}
		for _, v := range master.Variants {
			if v == nil || !strings.EqualFold(strings.TrimSpace(v.Codecs), "alac") || v.URI == "" {
				continue
			}
			match := alacGroup.FindStringSubmatch(strings.ToLower(v.Audio))
			if match == nil {
				continue
			}
			hz, e1 := strconv.Atoi(match[1])
			bits, e2 := strconv.Atoi(match[2])
			if e1 != nil || e2 != nil || hz <= 0 || bits <= 0 || hz > limit {
				continue
			}
			if hz < bestHz || (hz == bestHz && bits <= bestBits) {
				continue
			}
			target, err := base.Parse(v.URI)
			if err != nil {
				continue
			}
			best, bestHz, bestBits = target.String(), hz, bits
		}
		if bestHz == limit && bestBits >= 24 {
			break
		}
	}
	if best == "" {
		if failed != nil {
			return "", "", failed
		}
		return "", "", errNoALAC
	}
	return best, fmt.Sprintf("%dB-%.1fkHz", bestBits, float64(bestHz)/1000), nil
}
