package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/YushangLu/AM-Hub/internal/model"
)

var categories = []string{"songs", "albums", "artists", "playlists", "music-videos"}

func (c *Client) Charts(ctx context.Context, region string) (model.Page, error) {
	return c.ChartPage(ctx, region, "", 0, "")
}

type chartSet struct{ types, chart, key string }

var chartSets = []chartSet{
	{"songs,albums,playlists,music-videos", "most-played", ""},
	{"playlists", "city-top", "cityCharts"},
	{"playlists", "daily-global-top", "dailyGlobalTopCharts"},
}

func (c *Client) ChartPage(ctx context.Context, region, more string, offset int, genre string) (model.Page, error) {
	country, e := c.region(ctx, region, false)
	if e != nil {
		return model.Page{}, e
	}
	p := page("charts", country)
	p.Title = "排行榜"
	if offset < 0 || offset > 1000000 || genre != "" && !catalogID.MatchString(genre) {
		return p, errors.New("榜单筛选条件无效")
	}
	sets := chartSets
	if genre != "" {
		sets = sets[:1]
	}
	switch more {
	case "":
	case "cities":
		sets = chartSets[1:2]
	case "daily":
		sets = chartSets[2:]
	case "songs", "playlists", "albums", "music-videos":
		sets = []chartSet{{more, "most-played", ""}}
	default:
		return p, errors.New("没有这个榜单")
	}
	type result struct {
		data response
		err  error
	}
	results := make([]result, len(sets))
	var wg sync.WaitGroup
	for i, s := range sets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			args := paging(100, offset)
			if s.key != "" {
				args.Set("limit", "200")
			}
			args.Set("chart", s.chart)
			args.Set("types", s.types)
			if genre != "" {
				args.Set("genre", genre)
			}
			results[i].data, results[i].err = c.read(ctx, "/v1/catalog/"+country+"/charts", args)
		}()
	}
	wg.Wait()
	if ctx.Err() != nil {
		return p, ctx.Err()
	}
	for i, s := range sets {
		if results[i].err != nil {
			if i == 0 {
				return p, results[i].err
			}
			continue
		}
		keys := strings.Split(s.types, ",")
		if s.key != "" {
			keys = []string{s.key}
		}
		for _, key := range keys {
			var groups []section
			if json.Unmarshal(results[i].data.Results[key], &groups) != nil || len(groups) == 0 {
				continue
			}
			g := groups[0]
			if s.key == "" {
				g.appendTo(&p, key, offset)
				continue
			}
			dest, tab := &p.Cities, "cities"
			if key == "dailyGlobalTopCharts" {
				dest, tab = &p.Daily, "daily"
			}
			for _, r := range g.Data {
				if item, ok := r.card(country); ok && item.Kind == "playlist" {
					*dest = append(*dest, item)
				}
			}
			p.Next[tab] = nextOffset(g.Next, offset)
		}
	}
	if len(p.Songs)+len(p.Albums)+len(p.Playlists)+len(p.Videos)+len(p.Cities)+len(p.Daily) == 0 && offset == 0 {
		return p, errors.New("当前地区没有可用榜单")
	}
	return p, nil
}

func (c *Client) Browse(ctx context.Context, q, region, more string, offset int) (model.Page, error) {
	q = strings.TrimSpace(q)
	if q == "" || utf8.RuneCountInString(q) > 3000 || offset < 0 || offset > 1000000 {
		return model.Page{}, errors.New("请检查搜索词、链接和分页")
	}
	var ref share
	if link := pastedURL.FindString(q); link != "" {
		var e error
		ref, e = parseLink(strings.TrimRight(link, ").,】）"))
		if e != nil {
			return model.Page{}, e
		}
		if ref.country != "" {
			region = ref.country
		}
	} else if utf8.RuneCountInString(q) > 160 {
		return model.Page{}, errors.New("搜索词过长")
	}
	country, e := c.region(ctx, region, ref.library)
	if e != nil {
		return model.Page{}, e
	}
	ref.country = country
	p := page(first(ref.kind, "search"), country)
	root := "/v1/catalog/" + country
	if ref.library {
		root = "/v1/me/library"
	}
	if more == "videos" {
		more = "music-videos"
	}
	if ref.kind == "" {
		p.Title = q
		return c.categories(ctx, p, categories, more, offset, func(k string) (section, error) {
			args := paging(25, offset)
			args.Set("term", q)
			args.Set("types", k)
			data, e := c.read(ctx, root+"/search", args)
			if e != nil {
				return section{}, e
			}
			var items section
			if raw := data.Results[k]; len(raw) > 0 {
				if err := json.Unmarshal(raw, &items); err != nil {
					return items, errors.New("搜索结果格式有误")
				}
			}
			return items, nil
		})
	}
	path := root + "/" + ref.kind + "s/" + ref.id
	p.URL = ref.link()
	args := url.Values{}
	if ref.library {
		args.Set("include", "catalog")
	} else {
		switch ref.kind {
		case "album":
			args.Set("include", "tracks,artists")
		case "playlist":
			args.Set("include", "tracks")
		case "song":
			args.Set("include", "albums,artists")
		}
	}
	if ref.kind == "artist" {
		if more == "" {
			data, e := c.read(ctx, path, args)
			if e != nil {
				return p, e
			}
			if len(data.Data) == 0 {
				return p, errors.New("未找到艺人")
			}
			info, _ := data.Data[0].card(country)
			p.Title, p.Subtitle, p.Cover = info.Title, first(info.Detail, "艺人"), info.Cover
		}
		types := []string{"albums", "songs"}
		if ref.library {
			types = types[:1]
		}
		return c.categories(ctx, p, types, more, offset, func(k string) (section, error) {
			suffix := "/albums"
			args := paging(25, offset)
			if k == "songs" {
				suffix = "/view/top-songs"
			}
			if ref.library {
				args.Set("include", "catalog")
			}
			data, e := c.read(ctx, path+suffix, args)
			return data.section, e
		})
	}
	if more != "" {
		return p, errors.New("此内容已全部加载")
	}
	data, e := c.read(ctx, path, args)
	if e != nil {
		return p, e
	}
	if len(data.Data) == 0 {
		return p, errors.New("当前地区找不到这项内容")
	}
	parent := data.Data[0]
	a := parent.Attributes
	p.PlaylistArt = parent.playlistArt()
	if ref.library && ref.kind == "playlist" && parent.ID == ref.id && p.PlaylistArt != nil {
		p.Editable = a.CanEdit
		p.LibraryVersion, _ = c.LibrarySession()
	}
	p.Title, p.Cover, p.Subtitle = a.Name, a.cover(), first(a.ArtistName, a.CuratorName)
	if ref.library {
		if extra, ok := parent.related(); ok {
			if card, ok := extra.card(country); ok {
				p.FullURL = card.URL
				p.Cover = first(p.Cover, card.Cover)
			}
		}
	}
	addItems(&p, parent.Relationships["artists"].Data, parent)
	if ref.kind == "song" || ref.kind == "music-video" {
		addItems(&p, data.Data, resource{})
		if ref.kind == "song" && len(p.Songs) > 0 {
			p.FullURL = first(p.Songs[0].AlbumURL, p.FullURL)
			addItems(&p, parent.Relationships["albums"].Data, parent)
		}
		return p, nil
	}
	rows, ok := parent.Relationships["tracks"]
	trackPath := path + "/tracks"
	args = paging(100, 0)
	if ref.library {
		args.Set("include", "catalog")
	}
	if !ok || ref.library {
		data, e = c.read(ctx, trackPath, args)
		if ref.library && ref.kind == "playlist" && errors.Is(e, errNotFound) {
			// An empty playlist can return 404 for /tracks. Require an
			// explicit empty relationship on the same parent to accept it.
			check, err := c.read(ctx, path, url.Values{"include": {"tracks"}})
			if err == nil && len(check.Data) == 1 && check.Data[0].ID == ref.id {
				nested, ok := check.Data[0].Relationships["tracks"]
				if ok && nested.Data != nil && len(nested.Data) == 0 && nested.Next == "" {
					data = response{section: nested}
					e = nil
				}
			}
		}
		if e != nil {
			return p, e
		}
		rows = data.section
	}
	offset = 0
	for {
		addItems(&p, rows.Data, parent)
		if p.PlaylistArt != nil {
			addSamples(p.PlaylistArt, rows.Data)
			p.PlaylistArt.Complete = true
		}
		if rows.Next == "" {
			break
		}
		next := nextOffset(rows.Next, offset)
		u, _ := url.Parse(rows.Next)
		if next == 0 || u == nil || u.Path != trackPath {
			return p, errors.New("曲目分页异常，请稍后重试")
		}
		offset = next
		params := u.Query()
		if ref.library {
			params.Set("include", "catalog")
		}
		data, e = c.read(ctx, trackPath, params)
		if e != nil {
			return p, e
		}
		rows = data.section
	}
	if ref.kind == "album" {
		sort.SliceStable(p.Songs, func(i, j int) bool {
			a, b := p.Songs[i], p.Songs[j]
			if a.Disc != b.Disc {
				return a.Disc < b.Disc
			}
			if a.Number == 0 {
				return false
			}
			return b.Number == 0 || a.Number < b.Number
		})
		if a.TrackCount > 0 && a.TrackCount != len(p.Songs) {
			p.Subtitle = strings.TrimSpace(p.Subtitle + fmt.Sprintf("  ·  收录 %d 项，当前地区返回 %d 首", a.TrackCount, len(p.Songs)))
		}
	}
	return p, nil
}

// Each type has its own page cursor. A missing video result cannot hide albums.
func (c *Client) categories(ctx context.Context, p model.Page, kinds []string, more string, offset int, fetch func(string) (section, error)) (model.Page, error) {
	if more != "" {
		if !slices.Contains(kinds, more) {
			return p, errors.New("无效的分类")
		}
		kinds = []string{more}
	}
	sections := make([]section, len(kinds))
	errs := make([]error, len(kinds))
	var wg sync.WaitGroup
	for i, k := range kinds {
		wg.Add(1)
		go func() { defer wg.Done(); sections[i], errs[i] = fetch(k) }()
	}
	wg.Wait()
	if e := ctx.Err(); e != nil {
		return p, e
	}
	failures := 0
	for i, k := range kinds {
		if errs[i] != nil {
			failures++
			continue
		}
		sections[i].appendTo(&p, k, offset)
	}
	if failures == len(kinds) {
		return p, errs[0]
	}
	if failures > 0 {
		p.Subtitle = strings.TrimSpace(p.Subtitle + "  部分分类未加载，请稍后重试")
	}
	return p, nil
}

func (c *Client) Cloud(ctx context.Context, kind string, offset int) (model.Page, error) {
	if offset < 0 || offset > 1000000 {
		return model.Page{}, errors.New("无效的分页")
	}
	path, limit := "library/"+kind, 100
	switch kind {
	case "recent":
		path, limit = "recent/played/tracks", 30
	case "added":
		path, limit = "library/recently-added", 25
	case "forYou":
		path, limit = "recommendations", 10
	default:
		if !slices.Contains(categories, kind) {
			return model.Page{}, errors.New("资料库分类无效")
		}
	}
	country, e := c.region(ctx, "auto", true)
	if e != nil {
		return model.Page{}, e
	}
	p := page(kind, country)
	p.Title = map[string]string{"songs": "歌曲", "artists": "艺人", "albums": "专辑", "playlists": "播放列表", "music-videos": "音乐视频", "recent": "最近播放", "added": "最近添加", "forYou": "为你推荐"}[kind]
	args := paging(limit, offset)
	if slices.Contains(categories, kind) {
		args.Set("include", "catalog")
	}
	data, e := c.read(ctx, "/v1/me/"+path, args)
	if e != nil {
		return p, e
	}
	data.section.appendTo(&p, kind, offset)
	if kind == "forYou" {
		var collect func([]resource, int)
		collect = func(groups []resource, depth int) {
			if depth > 4 {
				return
			}
			for _, r := range groups {
				addItems(&p, r.Relationships["contents"].Data, r)
				collect(r.Relationships["recommendations"].Data, depth+1)
			}
		}
		collect(data.Data, 0)
	}
	return p, nil
}

// Write performs one explicit operation. The caller must confirm before calling.
// A transport failure after posting is not retried to prevent duplicate writes.
func (c *Client) Write(ctx context.Context, op, name, playlist string, tracks []model.Track) error {
	if !c.Signed() {
		return ErrSignIn
	}
	path := "/v1/me/library"
	args := url.Values{}
	seen := map[string]bool{}
	ids := []string{}
	items := []map[string]string{}
	for _, t := range tracks {
		if !catalogID.MatchString(t.ID) {
			return errors.New("请选择有曲库编号的歌曲")
		}
		if seen[t.ID] {
			continue
		}
		seen[t.ID] = true
		ids = append(ids, t.ID)
		items = append(items, map[string]string{"id": t.ID, "type": "songs"})
	}
	if len(ids) > 100 {
		return errors.New("每次最多添加 100 首歌曲")
	}
	var payload any
	switch op {
	case "addAlbum":
		ref, e := parseLink(playlist)
		if e != nil || ref.library || (ref.kind != "album" && ref.kind != "playlist") {
			return errors.New("请选择公开专辑或播放列表")
		}
		args.Set("ids["+ref.kind+"s]", ref.id)
	case "add":
		if len(ids) == 0 {
			return errors.New("请选择歌曲")
		}
		args.Set("ids[songs]", strings.Join(ids, ","))
	case "create":
		name = strings.TrimSpace(name)
		if name == "" || utf8.RuneCountInString(name) > 120 {
			return errors.New("请输入 1 至 120 个字符的歌单名称")
		}
		path += "/playlists"
		body := map[string]any{"attributes": map[string]any{"name": name, "isPublic": false}}
		if len(ids) > 0 {
			body["relationships"] = map[string]any{"tracks": map[string]any{"data": items}}
		}
		payload = body
	case "append":
		if len(ids) == 0 || !safeID.MatchString(playlist) || strings.Contains(playlist, "..") {
			return errors.New("请选择歌曲及播放列表")
		}
		path += "/playlists/" + playlist + "/tracks"
		payload = map[string]any{"data": items}
	default:
		return errors.New("未知资料库操作")
	}
	return c.call(ctx, "POST", path, args, payload, nil)
}
