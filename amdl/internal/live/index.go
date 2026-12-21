package live

import (
	"bytes"
	"encoding/binary"
	"github.com/itouakirai/mp4ff/mp4"
)

// Some single-file playlists omit HLS byte ranges but carry an MP4 segment
// index. Learn that index in flight, without a second request or a startup wait.
type indexReader struct {
	source  *track
	prefix  []byte
	scanned int
	done    bool
}

func (r *indexReader) Write(p []byte) (int, error) {
	const limit = 128 << 10
	n := len(p)
	if r.done || r.source.index.Load() != nil {
		return n, nil
	}
	r.prefix = append(r.prefix, p[:min(len(p), limit-len(r.prefix))]...)
	if len(r.prefix) >= limit {
		r.done = true
	}
	for r.scanned+8 <= len(r.prefix) {
		off := r.scanned
		length := int(binary.BigEndian.Uint32(r.prefix[off:]))
		name := string(r.prefix[off+4 : off+8])
		if name == "moof" || name == "mdat" || length < 8 || length > limit {
			r.done = true
			break
		}
		if off+length > len(r.prefix) {
			break
		}
		r.scanned += length
		if name != "sidx" {
			continue
		}
		r.done = true
		box, e := mp4.DecodeBox(uint64(off), bytes.NewReader(r.prefix[off:r.scanned]))
		idx, ok := box.(*mp4.SidxBox)
		if e != nil || !ok || idx.Timescale == 0 || len(idx.SidxRefs) < 2 || idx.FirstOffset > 1<<32 {
			break
		}
		next := &track{header: r.source.header, source: r.source.source, fallback: r.source.fallback, init: bytes.Clone(r.prefix[:off])}
		start := int64(r.scanned) + int64(idx.FirstOffset)
		at := 0.
		for _, ref := range idx.SidxRefs {
			if ref.ReferenceType != 0 || ref.ReferencedSize == 0 || ref.SubSegmentDuration == 0 {
				return n, nil
			}
			size := int64(ref.ReferencedSize)
			next.parts = append(next.parts, chunk{resource: next.header.resource, offset: start, size: size, at: at})
			start += size
			at += float64(ref.SubSegmentDuration) / float64(idx.Timescale)
		}
		if off > 0 {
			r.source.index.CompareAndSwap(nil, next)
		}
		break
	}
	if r.done {
		r.prefix = nil
	}
	return n, nil
}
