package player

import (
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// At is seconds from the start of the song. Untimed lines use -1.
type Line struct {
	At   float64
	Text string
}

var (
	stamp    = regexp.MustCompile(`\[(\d{1,4}):(\d{1,2})(?:[.:](\d{1,3}))?\]`)
	offset   = regexp.MustCompile(`(?i)\[offset:\s*([+-]?[0-9]+)\]`)
	wordTime = regexp.MustCompile(`<\d+:\d{1,2}(?:[.:]\d+)?>`)
	metadata = regexp.MustCompile(`(?i)^\[(ar|ti|al|by|offset|re|ve|au|length|id|tool|language):`)
)

func decimal(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v }
func parseLRC(raw string) []Line {
	var timed, plain []Line
	shift := 0.0
	if m := offset.FindStringSubmatch(raw); m != nil {
		shift = decimal(m[1]) / 1000
		if !finite(shift) {
			shift = 0
		}
	}
	for row := range strings.SplitSeq(strings.ReplaceAll(strings.TrimPrefix(raw, "\ufeff"), "\r", "\n"), "\n") {
		row = strings.TrimSpace(row)
		if row == "" || len(row) > 8192 || metadata.MatchString(row) {
			continue
		}
		tags := stamp.FindAllStringSubmatch(row, 256)
		text := strings.TrimSpace(wordTime.ReplaceAllString(stamp.ReplaceAllString(row, ""), ""))
		if text == "" {
			continue
		}
		if len(tags) == 0 {
			if len(plain) >= maxLyricLines {
				return nil
			}
			plain = append(plain, Line{At: -1, Text: text})
			continue
		}
		for _, m := range tags {
			if decimal(m[2]) >= 60 {
				continue
			}
			at := decimal(m[1])*60 + decimal(m[2]) + decimal("0."+m[3]) + shift
			timed = append(timed, Line{At: max(0, at), Text: text})
		}
		if len(timed) > maxLyricLines {
			return nil
		}
	}
	if len(timed) == 0 {
		return plain
	}
	return timeline(timed)
}

// Lines with the same timestamp (often original and translation) must remain
// visible together. Never invent a timestamp for untimed text.
func timeline(lines []Line) []Line {
	timed := make([]Line, 0, len(lines))
	for _, l := range lines {
		if l.At >= 0 && l.At < 600000 {
			timed = append(timed, l)
		}
	}
	if len(timed) == 0 {
		for i := range lines {
			lines[i].At = -1
		}
		return lines
	}
	sort.SliceStable(timed, func(i, j int) bool { return timed[i].At < timed[j].At })
	out := timed[:0]
	for _, l := range timed {
		if n := len(out); n > 0 && l.At == out[n-1].At {
			prev := &out[n-1]
			if prev.Text != l.Text && len(prev.Text)+len(l.Text) < 4080 {
				prev.Text += "  /  " + l.Text
			}
			continue
		}
		out = append(out, l)
	}
	return out
}
func timecode(t string) float64 {
	t = strings.TrimSpace(t)
	if t == "" {
		return -1
	}
	if strings.HasSuffix(t, "ms") {
		m, err := strconv.ParseFloat(strings.TrimSuffix(t, "ms"), 64)
		if err != nil || !finite(m) || m < 0 {
			return -1
		}
		return m / 1000
	}
	v := 0.0
	for _, component := range strings.Split(strings.TrimSuffix(t, "s"), ":") {
		n, err := strconv.ParseFloat(component, 64)
		if err != nil || !finite(n) || n < 0 {
			return -1
		}
		v = v*60 + n
	}
	return v
}
func parseTTML(raw string) []Line {
	d := xml.NewDecoder(strings.NewReader(raw))
	var lines []Line
	var text strings.Builder
	in := false
	head := false
	at := -1.0
	for {
		t, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil
		}
		switch el := t.(type) {
		case xml.StartElement:
			if el.Name.Local == "head" {
				head = true
			}
			if head {
				continue
			}
			if el.Name.Local == "p" {
				in = true
				at = -1
				text.Reset()
			}
			if in && at < 0 {
				for _, a := range el.Attr {
					if a.Name.Local == "begin" {
						at = timecode(a.Value)
					}
				}
			}
			if in && el.Name.Local == "br" {
				text.WriteString(" ")
			}
		case xml.CharData:
			if in {
				text.Write(el)
			}
		case xml.EndElement:
			if el.Name.Local == "head" {
				head = false
			}
			if in && el.Name.Local == "p" {
				if line := strings.Join(strings.Fields(text.String()), " "); line != "" && len(line) <= 8192 {
					if len(lines) >= maxLyricLines {
						return nil
					}
					lines = append(lines, Line{At: at, Text: line})
				}
				in = false
			}
		}
	}
	return timeline(lines)
}

const maxLyrics = 2 << 20
const maxLyricLines = 16384

func sidecar(path string) []Line {
	if info, e := os.Stat(path); e != nil || !info.Mode().IsRegular() || info.Size() > maxLyrics {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxLyrics+1))
	if err != nil || len(data) > maxLyrics {
		return nil
	}
	// Windows players also export UTF-16 LRC with a byte order mark.
	if len(data) >= 2 && (string(data[:2]) == "\xff\xfe" || string(data[:2]) == "\xfe\xff") {
		lo := 0
		if data[0] == 0xfe {
			lo = 1
		}
		runes := make([]uint16, 0, len(data)/2)
		for i := 2; i+1 < len(data); i += 2 {
			runes = append(runes, uint16(data[i+lo])|uint16(data[i+1-lo])<<8)
		}
		data = []byte(string(utf16.Decode(runes)))
	}
	if !utf8.Valid(data) {
		return nil
	}
	raw := strings.TrimPrefix(string(data), "\ufeff")
	if strings.EqualFold(filepath.Ext(path), ".ttml") {
		return parseTTML(raw)
	}
	return parseLRC(raw)
}
