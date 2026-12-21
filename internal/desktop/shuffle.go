package desktop

import (
	"math/rand/v2"
	"slices"
)

// Queue is always in audible order. The inverse mapping belongs to rows, not
// track IDs: playlists can deliberately contain the same recording twice.
func (r *Record) checkOrder() {
	n := len(r.Queue)
	if !r.Shuffle || n == 0 {
		r.ShuffleOrder = nil
		return
	}
	valid := len(r.ShuffleOrder) == n
	if valid {
		seen := make([]bool, n)
		for _, j := range r.ShuffleOrder {
			if j < 0 || j >= n || seen[j] {
				valid = false
				break
			}
			seen[j] = true
		}
	}
	if !valid {
		r.ShuffleOrder = make([]int, n)
		for i := range r.ShuffleOrder {
			r.ShuffleOrder[i] = i
		}
	}
}

func (u *UI) queueChanged() {
	u.nextRound = nil
	u.previousRound = nil
	u.cancelMix()
}

func (u *UI) insertQueue(i int, tracks ...T) {
	if len(tracks) == 0 {
		return
	}
	u.queueChanged()
	r := &u.db
	i = min(len(r.Queue), max(0, i))
	if r.Shuffle {
		// "Play next" remains next even if the listener restores album order.
		at := len(r.Queue)
		if i < len(r.Queue) {
			at = 0
			if i > 0 {
				at = r.ShuffleOrder[i-1] + 1
			}
		}
		for j, v := range r.ShuffleOrder {
			if v >= at {
				r.ShuffleOrder[j] += len(tracks)
			}
		}
		idx := make([]int, len(tracks))
		for j := range idx {
			idx[j] = at + j
		}
		r.ShuffleOrder = slices.Insert(r.ShuffleOrder, i, idx...)
	}
	r.Queue = slices.Insert(r.Queue, i, tracks...)
	if r.Current >= i {
		r.Current += len(tracks)
	}
}

func (r *Record) permute(perm []int) (inverse []int) {
	q := make([]T, len(perm))
	order := make([]int, len(perm))
	inverse = make([]int, len(perm))
	for i, j := range perm {
		q[i], order[i], inverse[j] = r.Queue[j], r.ShuffleOrder[j], i
	}
	r.Queue, r.ShuffleOrder = q, order
	if r.Current >= 0 {
		r.Current = inverse[r.Current]
	}
	return inverse
}

func (r *Record) shuffleFrom(keep int) {
	r.Shuffle = true
	r.checkOrder()
	n := len(r.Queue)
	if n < 2 {
		return
	}
	perm := rand.Perm(n)
	if keep >= 0 {
		j := slices.Index(perm, keep)
		perm[0], perm[j] = perm[j], perm[0]
	}
	// Make sure the action visibly changes the order when possible.
	if keep >= 0 && n > 2 && slices.IsSorted(perm) {
		perm[n-1], perm[n-2] = perm[n-2], perm[n-1]
	}
	r.permute(perm)
}

func (u *UI) playbackList() []T {
	switch u.screen.Key {
	case "local", "favs", "history":
		return u.visibleSongs(u.filter.Text())
	default:
		return u.visibleSongs("")
	}
}

// A row click normally queues just one recording. When enabling shuffle
// in that state, use its visible list, including any active filter.
func (u *UI) fillSingle() bool {
	r := &u.db
	if len(r.Queue) > 1 {
		return false
	}
	songs := u.playbackList()
	if len(songs) < 2 {
		return false
	}
	idx := -1
	if len(r.Queue) == 1 {
		idx = find(songs, r.Queue[0])
		if idx < 0 {
			return false
		}
	}
	q := slices.Clone(songs)
	if idx >= 0 {
		q[idx] = r.Queue[0]
	}
	r.Queue = q
	r.Current = idx
	r.ShuffleOrder = nil
	return true
}

func (u *UI) toggleShuffle() {
	u.queueChanged()
	r := &u.db
	if !r.Shuffle {
		u.fillSingle()
		r.shuffleFrom(r.Current)
		if r.Current < 0 && len(r.Queue) > 0 {
			r.Current = 0
		}
		if r.Repeat == 2 {
			r.Repeat = 0
		}
		u.notify("随机播放已开启")
	} else {
		r.checkOrder()
		perm := make([]int, len(r.Queue))
		for i, j := range r.ShuffleOrder {
			perm[j] = i
		}
		r.permute(perm)
		r.ShuffleOrder = nil
		r.Shuffle = false
		u.notify("已恢复原顺序")
	}
	u.queueScroll = max(0, r.Current*62-78)
	u.change()
}

func (u *UI) startList(ts []T, i int, shuffle bool) {
	if len(ts) == 0 {
		return
	}
	u.queueChanged()
	r := &u.db
	r.Queue = slices.Clone(ts)
	r.Current = -1
	r.ShuffleOrder = nil
	r.Shuffle = false
	if r.Repeat == 2 {
		r.Repeat = 0
	}
	if shuffle {
		r.shuffleFrom(-1)
	}
	u.playAt(i, false)
}

// A planned wrap can be inspected by the decoder without advancing the UI.
// Keep one inverse permutation so "previous" also works across a cycle boundary.
func (u *UI) nextIndex() int {
	r := &u.db
	n := len(r.Queue)
	if n == 0 {
		return -1
	}
	if r.Current+1 < n {
		return r.Current + 1
	}
	if !r.Shuffle || n == 1 {
		return 0
	}
	if len(u.nextRound) != n {
		p := rand.Perm(n)
		if ident(r.Queue[p[0]]) == ident(u.now()) {
			for j := 1; j < n; j++ {
				if ident(r.Queue[p[j]]) != ident(u.now()) {
					p[j], p[0] = p[0], p[j]
					break
				}
			}
		}
		u.nextRound = p
	}
	return u.nextRound[0]
}

func (u *UI) advance(delta int) int {
	r := &u.db
	n := len(r.Queue)
	if delta < 0 {
		if r.Current <= 0 && len(u.previousRound) == n && n > 0 {
			u.nextRound = r.permute(u.previousRound)
			u.previousRound = nil
			return n - 1
		}
		return (max(0, r.Current) + n - 1) % n
	}
	i := u.nextIndex()
	if r.Current == n-1 && len(u.nextRound) == n && n > 0 {
		u.previousRound = r.permute(u.nextRound)
		u.nextRound = nil
		return 0
	}
	return i
}

func (u *UI) step(delta int, automatic bool) {
	r := &u.db
	if len(r.Queue) == 0 {
		return
	}
	if automatic {
		if r.Repeat == 2 {
			u.playAt(r.Current, u.preview)
			return
		}
		if u.preview || r.Current+1 >= len(r.Queue) && r.Repeat == 0 {
			u.stop()
			return
		}
	}
	if delta > 0 && u.promoteMix() {
		return
	}
	u.playAt(u.advance(delta), false)
}
