// Package live connects a single playback session to the desktop app over
// inherited pipes. Nothing listens on a socket or writes the track to disk.
package live

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	fp "amdl/internal/fairplay-rip"
	rip "amdl/internal/widevine-rip"
	"amdl/internal/widevine-rip/runv5"
	"amdl/internal/wrapper"
	"github.com/grafov/m3u8"
)

type chunk struct {
	resource     string
	offset, size int64
	at           float64
}
type track struct {
	index     atomic.Pointer[track]
	header    chunk
	parts     []chunk
	source    rip.Stream
	segmented *segmentedAudio
	fallback  bool
	single    bool
	init      []byte
}

var invalid = errors.New("invalid media")
var client = &http.Client{Transport: mediaTransport(), CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if len(via) > 6 || !valid(req.URL.String()) {
		return invalid
	}
	return nil
}}

func mediaTransport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = 12 * time.Second
	t.TLSHandshakeTimeout = 10 * time.Second
	return t
}

// Only count time spent waiting for the network. A paused listener may leave
// the pipe backpressured for several minutes.
type mediaBody struct{ io.ReadCloser }

func (b mediaBody) Read(p []byte) (int, error) {
	timer := time.AfterFunc(15*time.Second, func() { b.Close() })
	n, e := b.ReadCloser.Read(p)
	timer.Stop()
	return n, e
}

func valid(s string) bool {
	u, e := url.Parse(s)
	if e != nil || u.User != nil {
		return false
	}
	// Loopback permits offline media fixtures with the same process protocol.
	if u.Scheme == "http" && u.Hostname() == "127.0.0.1" {
		return true
	}
	if u.Scheme != "https" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	for _, zone := range []string{".apple.com", ".itunes.com", ".apple.com.cn", ".mzstatic.com", ".aaplimg.com", ".apple-dns.net", ".applecdn.com"} {
		if strings.HasSuffix(h, zone) {
			return true
		}
	}
	return false
}
func open(ctx context.Context, part chunk) (io.ReadCloser, error) {
	if !valid(part.resource) || part.offset < 0 || part.size < 0 || part.size > 1<<34 || part.offset > 1<<36 {
		return nil, invalid
	}
	req, e := http.NewRequestWithContext(ctx, "GET", part.resource, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("Accept-Encoding", "identity")
	if part.size > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", part.offset, part.offset+part.size-1))
	}
	resp, e := client.Do(req)
	if e != nil {
		return nil, e
	}
	resp.Body = mediaBody{resp.Body}
	if resp.StatusCode == 206 && part.size > 0 && strings.HasPrefix(resp.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", part.offset)) {
		return &limited{Reader: io.LimitReader(resp.Body, part.size), Closer: resp.Body}, nil
	}
	if resp.StatusCode == 200 {
		if part.size == 0 {
			return resp.Body, nil
		}
		if part.offset > 0 {
			if _, e := io.CopyN(io.Discard, resp.Body, part.offset); e != nil {
				resp.Body.Close()
				return nil, e
			}
		}
		if part.size > 0 {
			return &limited{Reader: io.LimitReader(resp.Body, part.size), Closer: resp.Body}, nil
		}
	}
	resp.Body.Close()
	return nil, invalid
}

type limited struct {
	io.Reader
	io.Closer
}

func small(ctx context.Context, c chunk) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 14*time.Second)
	defer cancel()
	r, e := open(ctx, c)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	const max = 4 << 20
	b, e := io.ReadAll(io.LimitReader(r, max+1))
	if e != nil || len(b) == 0 || len(b) > max || c.size > 0 && int64(len(b)) != c.size {
		return nil, invalid
	}
	return b, nil
}

// Keep raw service responses and signed media URLs inside this process.
// Only stable failure categories are exposed to the desktop over exit status.
type startupError int

func (s startupError) Error() string { return "playback startup failed" }
func ExitStatus(err error) int {
	var s startupError
	if errors.As(err, &s) {
		return int(s)
	}
	return 1
}

func prepare(ctx context.Context, server, id string) (*track, error) {
	location, e := wrapper.GetWebplayback(server, id)
	if e != nil {
		switch {
		case strings.Contains(e.Error(), "code=401"), strings.Contains(e.Error(), "code=403"), strings.Contains(e.Error(), "returned 401"), strings.Contains(e.Error(), "returned 403"):
			return nil, startupError(27)
		case strings.Contains(e.Error(), "code=404"), strings.Contains(e.Error(), "returned 404"), e.Error() == "Unavailable":
			return nil, startupError(28)
		case strings.Contains(e.Error(), "code=429"), strings.Contains(e.Error(), "returned 429"):
			return nil, startupError(29)
		}
		return nil, startupError(21)
	}
	b, e := small(ctx, chunk{resource: location})
	if e != nil {
		return nil, startupError(22)
	}
	pl, e := rip.ParseMediaPlaylist(location, b, rip.DefaultKeyFormat)
	if e != nil {
		return nil, startupError(23)
	}
	stream, e := rip.PrepareStream(ctx, pl, runv5.LicenseExchange(server, id, pl.KeyURI()))
	if e != nil {
		return nil, startupError(24)
	}
	t, e := timeline(b, stream)
	if e != nil {
		return nil, startupError(25)
	}
	if !t.single {
		t.init, e = small(ctx, t.header)
		if e != nil {
			return nil, startupError(26)
		}
	}
	return t, nil
}
func timeline(b []byte, s rip.Stream) (*track, error) {
	decoded, kind, e := m3u8.DecodeFrom(bytes.NewReader(b), true)
	if e != nil || kind != m3u8.MEDIA || len(s.URLs) == 0 {
		return nil, invalid
	}
	pl := decoded.(*m3u8.MediaPlaylist)
	if pl.Map == nil {
		return nil, invalid
	}
	t := &track{source: s, header: chunk{s.URLs[0], pl.Map.Offset, pl.Map.Limit, 0}}
	at := 0.
	index := 1
	prev := t.header
	for _, seg := range pl.Segments {
		if seg == nil {
			continue
		}
		if index >= len(s.URLs) || math.IsNaN(seg.Duration) || math.IsInf(seg.Duration, 0) || seg.Duration < 0 {
			return nil, invalid
		}
		c := chunk{s.URLs[index], seg.Offset, seg.Limit, at}
		if c.size > 0 && c.offset == 0 && c.resource == prev.resource && prev.size > 0 {
			c.offset = prev.offset + prev.size
		}
		if c.resource == t.header.resource && c.size == 0 {
			t.single = true
		}
		if t.header.size == 0 && index == 1 && c.resource == t.header.resource && c.offset > 0 {
			t.header.size = c.offset
		}
		t.parts = append(t.parts, c)
		prev = c
		at += seg.Duration
		index++
	}
	if len(t.parts) == 0 {
		t.single = true
	}
	if t.single {
		t.header.size = 0
		t.header.offset = 0
	}
	return t, nil
}

func (t *track) start(at float64) (int, float64) {
	if t.single {
		return 0, at
	}
	i := 0
	for i+1 < len(t.parts) && t.parts[i+1].at <= at {
		i++
	}
	return i, max(0, at-t.parts[i].at)
}

// Coalesce contiguous ranges. Interrupting a seek closes the request immediately.
func (t *track) copyMedia(ctx context.Context, dst io.Writer, i int) error {
	if t.single {
		r, e := open(ctx, t.header)
		if e != nil {
			return e
		}
		defer r.Close()
		_, e = io.Copy(dst, io.TeeReader(r, &indexReader{source: t}))
		return e
	}
	if _, e := dst.Write(t.init); e != nil {
		return e
	}
	for i < len(t.parts) {
		c := t.parts[i]
		i++
		for c.size > 0 && i < len(t.parts) && t.parts[i].resource == c.resource && t.parts[i].size > 0 && t.parts[i].offset == c.offset+c.size && c.size < 1<<20 {
			c.size += t.parts[i].size
			i++
		}
		var last error
		for retry := 0; retry < 3; retry++ {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			r, e := open(ctx, c)
			if e == nil {
				n, err := io.Copy(dst, r)
				r.Close()
				if err == nil && (c.size == 0 && n > 0 || n == c.size && n != 0) {
					last = nil
					break
				}
				if c.size == 0 && n > 0 {
					return io.ErrUnexpectedEOF
				}
				if n > 0 {
					c.offset += n
					c.size -= n
				}
				e = io.ErrUnexpectedEOF
			}
			last = e
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(retry+1) * 120 * time.Millisecond):
			}
		}
		if last != nil {
			return last
		}
	}
	return nil
}

type output struct {
	sync.Mutex
	w io.Writer
}
type sink struct {
	out *output
	id  uint32
	ctx context.Context
}

func (s sink) frame(code uint32, payload []byte) error {
	s.out.Lock()
	defer s.out.Unlock()
	if e := s.ctx.Err(); e != nil {
		return e
	}
	var h [8]byte
	binary.LittleEndian.PutUint32(h[:4], s.id)
	binary.LittleEndian.PutUint32(h[4:], code)
	if _, e := s.out.w.Write(h[:]); e != nil {
		return e
	}
	if len(payload) > 0 {
		_, e := s.out.w.Write(payload)
		return e
	}
	return nil
}
func (s sink) Write(p []byte) (int, error) {
	n := 0
	for len(p) > 0 {
		size := min(32768, len(p))
		if e := s.frame(uint32(size), p[:size]); e != nil {
			return n, e
		}
		n += size
		p = p[size:]
	}
	return n, nil
}
func (t *track) send(s sink, at float64) {
	if indexed := t.index.Load(); indexed != nil && at > 0 {
		t = indexed
	}
	idx, skip := t.start(at)
	var b [8]byte
	if t.segmented != nil || t.fallback {
		if l := t.segmented; l != nil {
			binary.LittleEndian.PutUint32(b[:], uint32(l.rate))
			b[4] = byte(l.bits)
			if l.atmos {
				b[5] |= 2
				binary.LittleEndian.PutUint16(b[6:], uint16(l.kbps))
			}
		}
		if t.fallback {
			b[5] |= 1
		}
		if e := s.frame(0xfffffffd, b[:]); e != nil {
			return
		}
	}
	binary.LittleEndian.PutUint64(b[:], math.Float64bits(skip))
	if e := s.frame(0xfffffffe, b[:]); e != nil {
		return
	}
	pr, pw := io.Pipe()
	defer pr.Close()
	go func() { err := t.copyMedia(s.ctx, pw, idx); pw.CloseWithError(err) }()
	var err error
	if l := t.segmented; l != nil {
		err = fp.StreamFragments(s.ctx, l.server, l.id, l.segments[idx:], pr, s)
	} else if len(t.source.Key) == 0 {
		_, err = io.Copy(s, pr)
	} else {
		err = rip.DecryptMP4(pr, t.source.Key, s)
	}
	if err != nil {
		s.frame(0xffffffff, nil)
	} else {
		s.frame(0, nil)
	}
}

func Serve(args []string, in io.Reader, out io.Writer) error {
	if (len(args) != 2 && len(args) != 3) || !regexp.MustCompile("^[0-9]{1,24}$").MatchString(args[0]) {
		return invalid
	}
	port, e := strconv.Atoi(args[1])
	if e != nil || port < 1024 || port > 65535 {
		return invalid
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	ceiling := 0
	atmos := len(args) == 3 && args[2] == "atmos"
	if len(args) == 3 && !atmos {
		ceiling, e = strconv.Atoi(args[2])
		if e != nil {
			return invalid
		}
		switch ceiling {
		case -192000, -96000, -48000, 0, 48000, 96000, 192000:
		default:
			return invalid
		}
	}
	t, e := chooseStream(ctx, fmt.Sprintf("http://127.0.0.1:%d", port), args[0], ceiling, atmos)
	if e != nil {
		return e
	}
	output := &output{w: out}
	br := bufio.NewReader(in)
	var cancel context.CancelFunc
	for {
		var req [12]byte
		if _, e = io.ReadFull(br, req[:]); e != nil {
			if errors.Is(e, io.EOF) {
				return nil
			}
			return e
		}
		if cancel != nil {
			cancel()
		}
		id := binary.LittleEndian.Uint32(req[:])
		at := math.Float64frombits(binary.LittleEndian.Uint64(req[4:]))
		if id == 0 || at < 0 || math.IsInf(at, 0) || math.IsNaN(at) {
			return invalid
		}
		next, c := context.WithCancel(ctx)
		cancel = c
		go func() { defer c(); t.send(sink{output, id, next}, at) }()
	}
}
