package catalog

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/YushangLu/AM-Hub/internal/model"
)

// Only storefront-scoped public metadata is requested here. A destination
// from a response is never used as an API path or sent a user token.
var editorialPath = regexp.MustCompile("^/v1/(editorial/[a-z]{2}/(groupings(/[0-9]+)?|rooms/[0-9]+/contents)|recommendations/[a-z]{2}/personal-recommendation)$")
var noCollection = errors.New("这个地区暂时没有可浏览的内容")

func (r resource) editorialCard(country string) (model.Card, bool) {
	if x, ok := r.card(country); ok && x.Kind != "song" {
		return x, true
	}
	a := r.Attributes
	if !safeID.MatchString(r.ID) {
		return model.Card{}, false
	}
	x := model.Card{ID: r.ID, Title: first(a.ShortName, a.Name, a.EditorialNotes.Name), Cover: first(a.cover(), safeMedia(imageFormat.Replace(a.EditorialArtwork.SubscriptionCover.URL))), URL: a.URL}
	if x.Title == "" {
		return x, false
	}
	switch r.Type {
	case "apple-curators":
		if !catalogID.MatchString(r.ID) {
			return x, false
		}
		x.Kind = "category"
		x.URL = appleWeb + "/" + country + "/curator/" + r.ID
	case "editorial-items", "stations", "music-movies":
		if a.Link.Feature == "top-charts" || r.ID == "1514706977" {
			x.Kind = "charts"
			x.URL = ""
			return x, true
		}
		if r.Type == "editorial-items" && (a.Link.Feature == "music-videos" || x.Title == "音乐视频") {
			x.Kind = "videoCharts"
			x.URL = ""
			return x, true
		}
		if !strings.HasPrefix(x.URL, appleWeb+"/") || strings.ContainsAny(x.URL, "\\\r\n") {
			return x, false
		}
		x.Kind = "external"
		x.Detail = "Apple Music ↗"
	default:
		return x, false
	}
	return x, true
}

func (c *Client) Categories(ctx context.Context, region string) (model.Page, error) {
	country, e := c.region(ctx, region, false)
	if e != nil {
		return model.Page{}, e
	}
	p := page("categories", country)
	p.Title = "浏览分类"
	resp, e := c.read(ctx, "/v1/recommendations/"+country+"/personal-recommendation", url.Values{"platform": {"web"}, "name": {"search-landing"}})
	if ctx.Err() != nil {
		return p, ctx.Err()
	}
	seen := map[string]bool{}
	for _, block := range resp.Data {
		for _, r := range block.Relationships["contents"].Data {
			if item, ok := r.editorialCard(country); ok && !seen[item.ID] && (item.Kind == "category" || item.Kind == "external" || item.Kind == "charts" || item.Kind == "videoCharts") {
				seen[item.ID] = true
				p.Categories = append(p.Categories, item)
			}
		}
	}
	if len(p.Categories) == 0 {
		// A storefront without an editorial landing can still browse genre charts.
		genres, err := c.read(ctx, "/v1/catalog/"+country+"/genres", nil)
		if err != nil {
			if e != nil {
				return p, e
			}
			return p, err
		}
		for _, r := range genres.Data {
			if r.ID != "34" && catalogID.MatchString(r.ID) && r.Attributes.Name != "" {
				p.Categories = append(p.Categories, model.Card{ID: r.ID, Kind: "genre", Title: r.Attributes.Name})
			}
		}
	}
	if len(p.Categories) == 0 {
		return p, noCollection
	}
	return p, nil
}

func collectShelf(items []resource, country string, s *model.Shelf, depth int) {
	if depth > 4 {
		return
	}
	for _, r := range items {
		if r.Type == "editorial-elements" {
			for _, kind := range []string{"children", "contents"} {
				collectShelf(r.Relationships[kind].Data, country, s, depth+1)
			}
		} else if t, ok := r.track(country, resource{}); ok {
			s.Songs = append(s.Songs, t)
		} else if x, ok := r.editorialCard(country); ok {
			s.Cards = append(s.Cards, x)
		}
	}
}

func groupPage(p *model.Page, data []resource) {
	// Station promotions often provide many alternate artworks for a single
	// destination. Keep the full station rail in preference to a duplicate one.
	multi := map[string]bool{}
	var shelves []model.Shelf
	for _, group := range data {
		if p.Title == "" {
			p.Title = group.Attributes.Name
		}
		for _, tab := range group.Relationships["tabs"].Data {
			for _, section := range tab.Relationships["children"].Data {
				s := model.Shelf{Title: first(section.Attributes.Name, "编辑精选")}
				if room := section.Relationships["room"].Data; len(room) > 0 && catalogID.MatchString(room[0].ID) {
					s.ID = room[0].ID
				}
				collectShelf([]resource{section}, p.Region, &s, 0)
				seen := map[string]bool{}
				cards := s.Cards[:0]
				for _, item := range s.Cards {
					key := item.Kind + "/" + item.ID
					if !seen[key] {
						seen[key] = true
						cards = append(cards, item)
					}
				}
				s.Cards = cards
				if len(cards) > 1 {
					for _, item := range cards {
						if item.Kind == "external" {
							multi[item.ID] = true
						}
					}
				}
				if len(s.Songs)+len(s.Cards) > 0 {
					shelves = append(shelves, s)
				}
				if len(p.Songs) == 0 && len(s.Songs) > 0 {
					p.Songs = s.Songs
				}
			}
		}
	}
	for _, s := range shelves {
		if len(s.Songs) == 0 && len(s.Cards) == 1 && s.Cards[0].Kind == "external" && multi[s.Cards[0].ID] {
			continue
		}
		p.Shelves = append(p.Shelves, s)
	}
}

func (c *Client) Discover(ctx context.Context, region, curator string) (model.Page, error) {
	country, e := c.region(ctx, region, false)
	if e != nil {
		return model.Page{}, e
	}
	p := page("discover", country)
	path := "/v1/editorial/" + country + "/groupings"
	args := url.Values{"platform": {"web"}}
	var playlists []resource
	if curator == "" {
		p.Title = "发现音乐"
		args.Set("name", "music")
	} else {
		if !catalogID.MatchString(curator) {
			return p, noCollection
		}
		meta, err := c.read(ctx, "/v1/catalog/"+country+"/apple-curators/"+curator, url.Values{"include": {"playlists"}})
		if err != nil {
			return p, err
		}
		if len(meta.Data) == 0 {
			return p, noCollection
		}
		source := meta.Data[0]
		p.Kind = "category"
		p.Title = first(source.Attributes.ShortName, source.Attributes.Name)
		playlists = source.Relationships["playlists"].Data
		if group := source.Relationships["grouping"].Data; len(group) > 0 && catalogID.MatchString(group[0].ID) {
			path += "/" + group[0].ID
		} else {
			path = ""
		}
	}
	if path != "" {
		var resp response
		resp, e = c.read(ctx, path, args)
		if e == nil {
			groupPage(&p, resp.Data)
		}
	}
	if ctx.Err() != nil {
		return p, ctx.Err()
	}
	if len(p.Shelves) == 0 && len(playlists) > 0 {
		s := model.Shelf{Title: "精选歌单"}
		collectShelf(playlists, country, &s, 0)
		if len(s.Cards) > 0 {
			p.Shelves = append(p.Shelves, s)
		}
	}
	if len(p.Shelves) == 0 {
		if curator == "" {
			return c.Charts(ctx, country)
		}
		if e != nil {
			return p, e
		}
		return p, noCollection
	}
	return p, nil
}
func (c *Client) Room(ctx context.Context, region, id string, offset int) (model.Page, error) {
	country, e := c.region(ctx, region, false)
	if e != nil {
		return model.Page{}, e
	}
	p := page("shelf", country)
	if !catalogID.MatchString(id) || offset < 0 || offset > 1000000 {
		return p, noCollection
	}
	args := paging(100, offset)
	args.Set("platform", "web")
	data, e := c.read(ctx, "/v1/editorial/"+country+"/rooms/"+id+"/contents", args)
	if e != nil {
		return p, e
	}
	var s model.Shelf
	collectShelf(data.Data, country, &s, 0)
	p.Collection, p.Songs = s.Cards, s.Songs
	if n := nextOffset(data.Next, offset); n > 0 {
		if len(p.Collection) > 0 {
			p.Next["collection"] = n
		}
		if len(p.Songs) > 0 {
			p.Next["songs"] = n
		}
	}
	if len(p.Collection)+len(p.Songs) == 0 && offset == 0 {
		return p, noCollection
	}
	return p, nil
}
