package player

import (
	"io"
	"sync"
)

// Only armed for the final twelve seconds. One goroutine continues reading
// the existing decoder. A slow stream can still render every block immediately.
// Playback never waits for EOF or performs a second network seek.
type tailBuffer struct {
	mu            sync.Mutex
	ready         *sync.Cond
	audio         []byte
	source        io.Reader
	read, written int
	origin        float64
	stride        int
	done          bool
	err           error
	env           envelope
}

const tailLimit = 13 * bytesPerSecond

func (b *tailBuffer) start(r io.Reader, origin float64) {
	b.mu.Lock()
	b.source = r
	b.origin = origin
	b.ready = sync.NewCond(&b.mu)
	if b.stride == 0 {
		b.stride = frameBytes
	}
	b.audio = make([]byte, 13*sampleRate*b.stride)
	b.mu.Unlock()
	go b.fill()
}
func (b *tailBuffer) fill() {
	for offset := 0; offset < len(b.audio); {
		n, err := b.source.Read(b.audio[offset:min(offset+sampleRate*b.stride/20, len(b.audio))])
		b.mu.Lock()
		if n > 0 {
			b.env.feedFrames(b.audio[offset:offset+n], b.stride)
			offset += n
			b.written = offset
		}
		b.done = err != nil || offset == len(b.audio)
		b.err = err
		b.ready.Broadcast()
		b.mu.Unlock()
		if err != nil {
			return
		}
	}
}
func (b *tailBuffer) Read(dst []byte) (int, error) {
	b.mu.Lock()
	for b.read == b.written && !b.done {
		b.ready.Wait()
	}
	n := copy(dst, b.audio[b.read:b.written])
	b.read += n
	err := b.err
	b.mu.Unlock()
	if n > 0 {
		return n, nil
	}
	if err != nil {
		return 0, err
	}
	return b.source.Read(dst)
}
func (b *tailBuffer) summary(duration float64) (rhythm, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.written == 0 {
		return rhythm{}, false
	}
	end := b.origin + float64(b.written)/float64(sampleRate*b.stride)
	if b.written == 0 || (b.err != nil && b.err != io.EOF) || (b.err != io.EOF && end < duration-.08) {
		return rhythm{}, false
	}
	// Don't hide an interrupted or truncated network stream.
	if end < duration-2 || end > duration+2 {
		return rhythm{}, false
	}
	r := b.env.scan(end)
	r.end = end
	return r, true
}
