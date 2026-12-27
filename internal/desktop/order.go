package desktop

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type orderField uint8

const (
	original orderField = iota
	byName
	byArtist
	byAlbum
	byDuration
	byNumber
	byCount
	byGenre
	byReleased
	byAdded
	byModified
)

type listOrder struct {
	field      orderField
	descending bool
}

func (o listOrder) title(tab string) string {
	if o.field == original && o.descending {
		return "反向排列"
	}
	if o.field == byArtist && tab == "playlists" {
		return "按创建者"
	}
	return [...]string{"默认顺序", "按名称", "按艺人", "按专辑", "按时长", "按曲序", "按曲目数", "按音乐类型", "按发行日期", "按添加日期", "按更新日期"}[o.field]
}
func (o listOrder) direction() string {
	if o.field == original {
		return ""
	}
	if o.field >= byReleased {
		if o.descending {
			return "最新在前"
		}
		return "最早在前"
	}
	if o.descending {
		return "降序"
	}
	return "升序"
}

type orderKey struct {
	text   string
	number float64
}

func songKey(t T, f orderField) (k orderKey) {
	switch f {
	case byName:
		k.text = t.Title
	case byArtist:
		k.text = t.Artist
	case byAlbum:
		k.text = t.Album
	case byDuration:
		k.number = t.Seconds
	case byNumber:
		if t.Number > 0 {
			k.number = float64(max(t.Disc, 1))*1e6 + float64(t.Number)
		}
	case byReleased:
		k.text = t.Released
	case byAdded:
		k.text = t.Added
	}
	return
}
func cardKey(c Card, f orderField) (k orderKey) {
	switch f {
	case byName:
		k.text = c.Title
	case byArtist:
		k.text = c.Artist
	case byCount:
		k.number = float64(c.Count)
	case byGenre:
		k.text = c.Genre
	case byReleased:
		k.text = c.Released
	case byAdded:
		k.text = c.Added
	case byModified:
		k.text = c.Modified
	}
	return
}

// Only sort private view copies. Equal values keep the service's order and
// incomplete metadata always follows known values, even when descending.
func applyOrder[T any](items []T, o listOrder, key func(T, orderField) orderKey) {
	if o.field == original {
		if o.descending {
			slices.Reverse(items)
		}
		return
	}
	var names *collate.Collator
	if o.field == byName || o.field == byArtist || o.field == byAlbum || o.field == byGenre {
		names = collate.New(language.Chinese, collate.IgnoreCase, collate.Numeric)
	}
	slices.SortStableFunc(items, func(a, b T) int {
		x, y := key(a, o.field), key(b, o.field)
		if (x == orderKey{}) != (y == orderKey{}) {
			if x == (orderKey{}) {
				return 1
			}
			return -1
		}
		d := cmp.Compare(x.number, y.number)
		if x.text != y.text {
			if names == nil {
				d = strings.Compare(x.text, y.text)
			} else {
				d = names.CompareString(x.text, y.text)
			}
		}
		if o.descending {
			return -d
		}
		return d
	})
}

type cardView struct {
	source *Card
	order  listOrder
	items  []Card
}

func (u *UI) orderedCards(cards []Card) []Card {
	o := u.screen.orders[u.screen.Tab]
	if len(cards) < 2 || o == (listOrder{}) {
		return cards
	}
	v := &u.sortedCards
	if v.source != &cards[0] || len(cards) != len(v.items) || v.order != o {
		*v = cardView{&cards[0], o, slices.Clone(cards)}
		applyOrder(v.items, o, cardKey)
	}
	return v.items
}

func (u *UI) setOrder(o listOrder) {
	s := &u.screen
	if s.orders == nil {
		s.orders = make(map[string]listOrder)
	}
	s.orders[s.Tab] = o
	s.Offset = 0
}

func (u *UI) orderActions() []action {
	s := &u.screen
	var rows []action
	var cards []Card
	for _, g := range resultGroups(s.Data, 0) {
		if g.key == s.Tab {
			cards = g.cards
			break
		}
	}
	songs := u.songs()
	for f := original; f <= byModified; f++ {
		if f > byName {
			if s.Tab == "songs" {
				if !slices.ContainsFunc(songs, func(t T) bool { return songKey(t, f) != (orderKey{}) }) {
					continue
				}
			} else if !slices.ContainsFunc(cards, func(c Card) bool { return cardKey(c, f) != (orderKey{}) }) {
				continue
			}
		}
		newestFirst := f >= byReleased
		for _, desc := range []bool{newestFirst, !newestFirst} {
			o := listOrder{f, desc}
			icon := "circle"
			if o == s.orders[s.Tab] {
				icon = "checked"
			}
			rows = append(rows, action{icon, o.title(s.Tab), o.direction(), func() { u.setOrder(o) }})
		}
	}
	return rows
}

// Each field offers both directions in one row. Selecting a direction
// commits it immediately without a second trip through the menu.
func (u *UI) orderPanel(area R, rows []action) {
	const pitch = 54
	u.scroll("menu:sort", area, &u.modalScroll, pitch*len(rows)/2+16, func(y int) {
		x, w := area.x+12, area.w-36
		for i := 0; i+1 < len(rows); i += 2 {
			start := y + i/2*pitch + 12
			left := x
			if i > 0 {
				left = x + w - min(228, w*61/100)
				colour := fg
				if rows[i].icon == "checked" || rows[i+1].icon == "checked" {
					colour = accent
				}
				u.text(R{x, start, left - x - 6, 36}, rows[i].title, 14, colour, colour == accent)
			}
			u.box(R{left, start, x + w - left, 36}, 10, alpha(fg, 10))
			width := (x + w - left) / 2
			for j := range 2 {
				a := rows[i+j]
				r := R{left + j*width, start, width, 36}
				h := u.hot("sort-item"+strconv.Itoa(i+j), r, "")
				checked := a.icon == "checked"
				c := sub
				if checked {
					u.box(r.shrink(2), 8, accent)
					c = ink
				} else if h.over {
					u.box(r.shrink(2), 8, alpha(fg, 15))
					c = fg
				}
				u.text(r, first(a.detail, a.title), 13, c, checked, 1)
				if h.clicked {
					u.intent = func() { u.act(a.fn) }
				}
			}
		}
	})
}

func (u *UI) cardOrderBar(r R) {
	o := u.screen.orders[u.screen.Tab]
	text := tr(o.title(u.screen.Tab))
	if d := o.direction(); d != "" {
		text += "  ·  " + tr(d)
	}
	y := r.y + (r.h-32)/2
	w := min(r.w, u.labelWidth(text, 13, bodyText)+64)
	x := r.x + r.w - w
	h := u.hot("sort", R{x, y, w, 32}, "排序方式")
	color := sub
	if o != (listOrder{}) {
		color = accent
	}
	if h.over {
		u.box(R{x, y, w, 32}, 8, alpha(color, 16))
	}
	u.icon(R{x + 6, y, 24, 32}, "sort", 18, color)
	u.mediaText(R{x + 33, y, w - 55, 32}, text, 13, color, false)
	u.icon(R{x + w - 22, y, 18, 32}, "down", 14, color)
	if h.clicked {
		u.intent = func() { u.pop("sort") }
	}
}
