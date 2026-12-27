package player

import (
	"encoding/binary"
	"math"
	"sync"
)

// One combined RMS value per 10 ms. The analyzer retains only a fixed
// ring of levels; the audio read-ahead is bounded separately.
const (
	frameBytes     = 8
	blockFrames    = sampleRate / 100
	analysisBlocks = 700
	introBytes     = analysisBlocks * blockFrames * frameBytes
)

type envelope struct {
	mu             sync.Mutex
	blocks, lows   [analysisBlocks]float64
	low            [6]float64
	bass           float64
	count, samples int
	sum, peak      float64
	partial        [24]byte
	used           int
}

func sample32(b []byte) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(b))) }
func put32(b []byte, v float64) { binary.LittleEndian.PutUint32(b, math.Float32bits(float32(v))) }

func (a *envelope) feed(b []byte) { a.feedFrames(b, frameBytes) }
func (a *envelope) feedFrames(b []byte, stride int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for len(b) > 0 {
		var f []byte
		if a.used == 0 && len(b) >= stride {
			f, b = b[:stride], b[stride:]
		} else {
			n := copy(a.partial[a.used:stride], b)
			a.used += n
			b = b[n:]
			if a.used < stride {
				break
			}
			a.used = 0
			f = a.partial[:]
		}
		for ch := 0; ch < stride; ch += 4 {
			sample := sample32(f[ch:])
			if !finite(sample) {
				sample = 0
			}
			lp := &a.low[ch/4]
			*lp += .021 * (sample - *lp)
			a.bass += *lp * *lp
			a.sum += sample * sample
			a.peak = max(a.peak, math.Abs(sample))
		}
		a.samples++
		if a.samples == blockFrames {
			a.lows[a.count%analysisBlocks] = math.Sqrt(a.bass / float64((stride/4)*blockFrames))
			a.bass = 0
			a.blocks[a.count%analysisBlocks] = math.Sqrt(a.sum / float64((stride/4)*blockFrames))
			a.samples, a.sum = 0, 0
			a.count++
		}
	}
}

type rhythm struct {
	accent                           float64
	bar                              bool
	level, tail, lead, period, phase float64
	end, gap, head, body, peak       float64
}

// Detect a periodic train of positive energy changes. Require repeated
// support, so an isolated drum hit or steady tone won't invent a tempo.
func (a *envelope) scan(end float64) rhythm {
	a.mu.Lock()
	n := min(analysisBlocks, a.count)
	var v, bass [analysisBlocks]float64
	for j := range n {
		v[j] = a.blocks[(a.count-n+j)%analysisBlocks]
		bass[j] = a.lows[(a.count-n+j)%analysisBlocks]
	}
	end -= float64(a.samples) / sampleRate
	peak := a.peak
	a.mu.Unlock()
	r := rhythm{peak: peak}
	if n < 2 {
		return r
	}
	for j, x := range v[:n] {
		r.level += x * x
		if j >= n-80 {
			r.tail += x * x
		}
	}
	r.level = math.Sqrt(r.level / float64(n))
	r.tail = math.Sqrt(r.tail / float64(min(80, n)))
	gate := max(.0003, min(.003, r.level*.03))
	for j, x := range v[:n] {
		if x > gate {
			r.lead = max(0, float64(j-2)*.01)
			break
		}
	}
	// Keep the leading transient and identify the last audible region, even
	// with low-level encoder noise after a fade. Measure the intro after its
	// initial silence rather than averaging the silence into its loudness.
	rms := func(i, j int) float64 {
		var p float64
		for _, x := range v[i:j] {
			p += x * x
		}
		return math.Sqrt(p / float64(max(1, j-i)))
	}
	first := min(n, int(r.lead*100))
	r.head = rms(first, min(n, first+180))
	last := n
	for last > 0 && v[last-1] < max(.0004, min(.0035, r.level*.06)) {
		last--
	}
	if last > 0 {
		r.gap = max(0, float64(n-last-3)/100)
		r.body = rms(max(0, last-180), last)
		if r.gap > .08 {
			r.tail = rms(max(0, last-70), last)
		}
	}
	// Treat a sustained fade below the musical floor separately from
	// digital silence. The final tail may be several seconds of dither,
	// room noise, or an isolated encoder tick. Never discard a later phrase.
	if n >= 100 && r.level > .002 {
		floor := max(.009, min(.023, r.level*.11))
		for j := n; j >= 10; j -= 5 {
			if rms(j-10, j) >= floor {
				if quiet := float64(n-j) / 100; quiet > .55 {
					r.gap = max(r.gap, quiet-.28)
				}
				break
			}
		}
	}
	if n < 220 || r.level < .001 {
		return r
	}
	var pulses [analysisBlocks]float64
	energy := 0.
	for j := 2; j < n; j++ {
		// A kick can be buried under a sustained vocal or a string pad.
		// Combine low-band and broadband attacks without folding stereo to mono.
		pulses[j] = max(0, v[j]-(v[j-1]+v[j-2])*.5-r.level*.08) +
			1.35*max(0, bass[j]-(bass[j-1]+bass[j-2])*.5-r.level*.035)
		energy += pulses[j] * pulses[j]
	}
	if energy < r.level*r.level*.25 {
		return r
	}
	best, lag := .29, 0
	for d := 32; d <= min(94, n/3); d++ {
		dot := 0.
		for j := d; j < n; j++ {
			i := j - d
			dot += pulses[j] * max(pulses[i], .76*pulses[max(0, i-1)], .76*pulses[i+1])
		}
		if score := dot / energy; score > best && (lag == 0 || d != lag*2 || score > best*1.16) {
			lag, best = d, score
		}
	}
	if lag == 0 {
		return r
	}
	// Fit the beat grid to the strongest phase, allowing minor drift.
	strength, anchor := 0., 0
	for i := 0; i < lag; i++ {
		sum := 0.
		for j := i; j < n; j += lag {
			sum += pulses[j] + .5*(pulses[max(0, j-1)]+pulses[min(n-1, j+1)])
		}
		if sum > strength {
			strength, anchor = sum, i
		}
	}
	count, sx, sy, sxx, sxy := 0., 0., 0., 0., 0.
	var accents, hits [4]float64
	syy := 0.
	for j := anchor; j < n; j += lag {
		k := j
		for i := max(0, j-4); i <= min(n-1, j+4); i++ {
			if pulses[i] > pulses[k] {
				k = i
			}
		}
		if pulses[k] < r.level*.12 {
			continue
		}
		x, y := float64(j/lag), float64(k)
		accents[int(x)%4] += pulses[k]
		hits[int(x)%4]++
		syy += y * y
		count++
		sx += x
		sy += y
		sxx += x * x
		sxy += x * y
	}
	if count >= 4 && count*float64(lag) >= float64(n)*.46 {
		step := (count*sxy - sx*sy) / (count*sxx - sx*sx)
		intercept := (sy - step*sx) / count
		// Reject accidental correlations whose beat positions scatter.
		if (syy-intercept*sy-step*sxy)/count > 4.84 {
			return r
		}
		r.period = step / 100
		r.phase = end - float64(n)/100 + intercept/100
		top, runner := 0., 0.
		for k, v := range accents {
			if hits[k] < 2 {
				continue
			}
			score := v / hits[k]
			if score > top {
				runner, top = top, score
				r.accent = r.phase + float64(k)*r.period
			} else {
				runner = max(runner, score)
			}
		}
		r.bar = runner > 0 && top > 1.28*runner && count >= 8
	}
	return r
}

type cue struct {
	at, skip, rate, until float64
	shape                 blendShape
}

// A modest S-curve concentrates the overlap in the middle and avoids
// turning down the first voice abruptly. Limit extra simultaneous energy
// in dense sections, keeping both endpoints exact.
func gain(x float64) float64 {
	x = max(0, min(1, x))
	x = x + .52*x*(1-x)*(2*x-1)
	return math.Sin(x*math.Pi/2) * (1 - .026*math.Sin(x*math.Pi))
}

type blendShape struct {
	early, trimIn, trimOut, peakIn, peakOut float64
	beat, pivot                             float64
	dense                                   bool
}

func (s blendShape) rise(x float64) float64 {
	x = min(1, max(0, x))
	mid := 4 * x * (1 - x)
	return gain(x+s.early*mid) * (1 - s.trimIn*mid)
}
func (s blendShape) fall(x float64) float64 {
	x = min(1, max(0, x))
	return gain(1-x) * (1 - s.trimOut*4*x*(1-x))
}

// Predict the worst summed peak at the current master level.
// Only reserve headroom where needed, without compressing quiet songs.
func (s blendShape) pair(x, master float64) (float64, float64) {
	a, b := s.fall(x), s.rise(x)
	scale := max(1., master*(a*s.peakOut+b*s.peakIn))
	return a / scale, b / scale
}

func planCue(out, in rhythm, duration float64) cue {
	// Skip only measured silence. Leave room in the decoded intro for the
	// stretch to settle back to natural time before the live stream resumes.
	c := cue{skip: min(3.5, in.lead), rate: 1}
	c.shape.peakOut = min(1, out.peak)
	c.shape.peakIn = min(1, in.peak)
	end := duration
	if out.end > 0 {
		end = min(duration, out.end)
	}
	gap := 0.
	if out.end > 0 {
		gap = min(5.7, out.gap)
	}
	c.until = end - gap - .06
	overlap := 3.35
	fading := out.tail < .003 || out.tail < out.level*.45
	softer := in.head < .018 || in.head < in.level*.5
	switch {
	case fading:
		overlap = 5.05
		c.shape.early = .115
		if out.level < .025 {
			c.shape.early = .185
		}
		if in.head > .14 && out.level > .075 {
			c.shape.early = .045
			c.shape.trimIn = .09
		}
	case softer:
		overlap = 4.2
		c.shape.early = .075
	case out.body > .105 && in.head > .105:
		overlap = 2.1
	case out.level > .105 && in.level > .105:
		overlap = 2.45
	}
	if !fading && in.head > 0 && out.body > 0 {
		// Gently duck only the louder deck during overlap. A song keeps its
		// own mastering level outside the blend.
		bias := math.Log2(in.head / out.body)
		c.shape.trimIn = min(.185, max(0, bias-.30)*.115)
		c.shape.trimOut = min(.125, max(0, -bias-.45)*.075)
	}
	c.shape.dense = out.body > .105 && in.head > .105
	beat := false
	if out.period > 0 && in.period > 0 {
		ratio := in.period / out.period
		if ratio > 1.85 {
			ratio *= .5
		} else if ratio < .545 {
			ratio *= 2
		}
		if math.Abs(ratio-1) <= .06 && !fading && c.skip < 1.2 {
			beat = true
			c.rate = ratio
			overlap = 8 * out.period
			if overlap > 5.45 {
				overlap /= 2
			}
		} else if !fading && !softer {
			overlap = min(overlap, 1.85)
		}
	}
	overlap = min(overlap, 6.55-c.skip)
	c.at = c.until - overlap
	if beat {
		first := out.phase - (in.phase-c.skip)/c.rate
		step := max(out.period, in.period/c.rate)
		grid := func(anchor, period float64) float64 { return anchor + math.Round((c.at-anchor)/period)*period }
		at := grid(first, step)
		if out.bar && in.bar && math.Abs(in.period/c.rate-out.period) < .005 {
			aligned := grid(out.accent-(in.accent-c.skip)/c.rate, 4*step)
			if c.until-aligned >= 2.25 && c.until-aligned <= 5.75-c.skip && aligned >= duration-9.35 {
				at = aligned
			}
		}
		c.at = at
		c.shape.beat = step
		c.shape.pivot = out.phase
		if out.bar {
			c.shape.pivot = out.accent
		}
	}
	// Leave pre-roll for slower decoders. Prefer shortening a crossfade to
	// playing several seconds of padding at the end of a file.
	c.at = max(duration-9.35, c.at)
	if beat {
		period := c.shape.beat
		if out.bar {
			period *= 4
		}
		center := (c.at + c.until) * .5
		target := c.shape.pivot + math.Round((center-c.shape.pivot)/period)*period
		if math.Abs(target-center) > (c.until-c.at)*.24 {
			target = out.phase + math.Round((center-out.phase)/out.period)*out.period
		}
		c.shape.pivot = target
	}
	return c
}

// Time-domain overlap-add with waveform matching. Match the front channels
// and apply identical splice positions to every channel. The final section is copied at
// 1x so the remaining stream splices back without changing pitch.
func matchIntro(b []byte, rate float64) ([]byte, float64) { return matchFrames(b, rate, frameBytes) }
func matchFrames(b []byte, rate float64, width int) ([]byte, float64) {
	const hop = sampleRate / 50
	const radius = sampleRate / 160
	n := len(b) / width
	if math.Abs(rate-1) < .002 || math.Abs(rate-1) > .061 || n < 2*sampleRate {
		return b, 0
	}
	result := make([]byte, 0, (n+n/10)*width)
	result = append(result, b[:2*hop*width]...)
	sample := func(buf []byte, j int) float64 {
		x := sample32(buf[j*width:]) + sample32(buf[j*width+4:])
		if width > 8 {
			x += sample32(buf[j*width+8:])
		}
		return x
	}
	lastEnd := 2 * hop
	target := 0.
	for {
		remaining := float64(n) - target
		speed := 1 + (rate-1)*min(1., remaining/sampleRate)
		target += hop * speed
		center := int(math.Round(target))
		start := len(result)/width - hop
		if center+hop*2+radius >= n {
			result = append(result, b[lastEnd*width:]...)
			break
		}
		best, score := center, math.Inf(1)
		loss := func(j, stride int) float64 {
			sum := 0.
			for k := 0; k < hop; k += stride {
				diff := sample(result, start+k) - sample(b, j+k)
				sum += diff * diff
			}
			return sum + 1e-10*math.Abs(float64(j-center))
		}
		for j := center - radius; j <= center+radius; j += 8 {
			if x := loss(j, 24); x < score {
				score, best = x, j
			}
		}
		base := best
		score = math.Inf(1)
		for j := max(center-radius, base-7); j <= min(center+radius, base+7); j++ {
			if x := loss(j, 6); x < score {
				score, best = x, j
			}
		}
		for k := 0; k < hop; k++ {
			f := float64(k) / hop
			f = f * f * (3 - 2*f)
			for ch := 0; ch < width; ch += 4 {
				dst := result[(start+k)*width+ch:]
				src := b[(best+k)*width+ch:]
				put32(dst, sample32(dst)*(1-f)+sample32(src)*f)
			}
		}
		lastEnd = best + 2*hop
		result = append(result, b[(best+hop)*width:(best+2*hop)*width]...)
	}
	return result, float64(len(b)-len(result)) / float64(sampleRate*width)
}
