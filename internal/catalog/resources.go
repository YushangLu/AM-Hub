package catalog

import (
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/YushangLu/AM-Hub/internal/model"
)

type response struct {
	section
	Results map[string]json.RawMessage
	Errors  []json.RawMessage
}
type section struct {
	Data []resource
	Next string
}
type resource struct {
	ID, Type      string
	Attributes    attrs
	Relationships map[string]section
}
type attrs struct {
	ShortName        string
	EditorialNotes   struct{ Name string }
	EditorialArtwork struct{ SubscriptionCover, StandardSquare, ArtistHero struct{ URL string } }
	Link             struct{ Feature string }

	CanEdit                                                    bool
	ExtendedAssetURLs                                          struct{ EnhancedHLS string }
	DateAdded, LastModifiedDate                                string
	Name, ArtistName, AlbumName, CuratorName, URL, ReleaseDate string
	GenreNames, AudioTraits                                    []string
	DurationInMillis                                           float64
	TrackCount, TrackNumber, DiscNumber                        int
	IsPrerelease                                               bool
	Artwork                                                    struct {
		URL           string
		Width, Height int
	}
	Previews   []struct{ URL string }
	PlayParams *struct{ CatalogID string }
}
type share struct {
	kind, id, country string
	library           bool
}

var pastedURL = regexp.MustCompile(`(?i)https?://[^\s，。；”》<>"]+`)

func parseLink(s string) (share, error) {
	invalid := errors.New("请输入 Apple Music 单曲、专辑、艺人、播放列表或音乐视频链接")
	u, e := url.Parse(s)
	if e != nil || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || (u.Port() != "" && u.Port() != "443" && u.Port() != "80") {
		return share{}, invalid
	}
	switch strings.ToLower(u.Hostname()) {
	case "music.apple.com", "geo.music.apple.com", "embed.music.apple.com", "classical.music.apple.com", "itunes.apple.com", "geo.itunes.apple.com":
	default:
		return share{}, invalid
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	out := share{}
	if countryRE.MatchString(strings.ToLower(parts[0])) {
		out.country = strings.ToLower(parts[0])
		parts = parts[1:]
	}
	if len(parts) > 0 && (parts[0] == "music" || parts[0] == "classical") {
		parts = parts[1:]
	}
	if len(parts) > 0 && parts[0] == "library" {
		out.library = true
		parts = parts[1:]
	}
	if len(parts) < 2 {
		return share{}, invalid
	}
	out.kind = strings.TrimSuffix(strings.ToLower(parts[0]), "s")
	switch out.kind {
	case "song", "album", "artist", "playlist", "music-video":
	default:
		return share{}, invalid
	}
	out.id = parts[len(parts)-1]
	if !out.library && strings.HasPrefix(out.id, "id") && catalogID.MatchString(out.id[2:]) {
		out.id = out.id[2:]
	}
	if !safeID.MatchString(out.id) || strings.Contains(out.id, "..") || (!out.library && out.kind != "playlist" && !catalogID.MatchString(out.id)) {
		return share{}, invalid
	}
	if id := u.Query().Get("i"); !out.library && out.kind == "album" && catalogID.MatchString(id) {
		out.kind = "song"
		out.id = id
	}
	return out, nil
}
func (s share) link() string {
	lib := ""
	if s.library {
		lib = "library/"
	}
	return appleWeb + "/" + s.country + "/" + lib + s.kind + "/" + s.id
}
func safeMedia(s string) string {
	if !strings.HasPrefix(s, "https://") {
		return ""
	}
	u, e := url.Parse(s)
	if e != nil || u.User != nil || u.Port() != "" {
		return ""
	}
	h := strings.ToLower(u.Hostname())
	if strings.HasSuffix(h, ".mzstatic.com") || strings.HasSuffix(h, ".apple.com") || strings.HasSuffix(h, ".itunes.com") {
		return s
	}
	return ""
}

var imageFormat = strings.NewReplacer(
	"{w}", "640", "{h}", "640", "{f}", "jpg", "{c}", "bb")

var encodedSlot = regexp.MustCompile(`%7[bB]([whfc])%7[dD]`)

func ArtworkHost(u *url.URL) bool {
	return u != nil && u.Scheme == "https" && u.User == nil && (u.Port() == "" || u.Port() == "443") && strings.HasSuffix(strings.ToLower(u.Hostname()), ".mzstatic.com")
}

func (a attrs) cover() string {
	for _, raw := range []string{a.Artwork.URL, a.EditorialArtwork.StandardSquare.URL, a.EditorialArtwork.SubscriptionCover.URL, a.EditorialArtwork.ArtistHero.URL} {
		if raw == "" {
			continue
		}
		src := imageFormat.Replace(encodedSlot.ReplaceAllString(strings.TrimSpace(raw), "{$1}"))
		u, err := url.Parse(src)
		if err == nil && ArtworkHost(u) && !strings.ContainsAny(u.Path, "{}") {
			return src
		}
	}
	return ""
}
func (r resource) related() (resource, bool) {
	items := r.Relationships["catalog"].Data
	if len(items) == 0 {
		return resource{}, false
	}
	return items[0], true
}

func (r resource) card(country string) (model.Card, bool) {
	kind := strings.TrimSuffix(strings.TrimPrefix(r.Type, "library-"), "s")
	switch kind {
	case "album", "artist", "playlist", "music-video", "song":
	default:
		return model.Card{}, false
	}
	if !safeID.MatchString(r.ID) {
		return model.Card{}, false
	}
	lib := strings.HasPrefix(r.Type, "library-")
	a := r.Attributes
	extra, _ := r.related()
	if lib && kind == "artist" && extra.Type == "artists" {
		if card, ok := extra.card(country); ok {
			card.Cover = first(card.Cover, a.cover())
			card.Added = a.DateAdded
			return card, true
		}
	}
	var info []string
	genre := ""
	if len(a.GenreNames) > 0 {
		genre = a.GenreNames[0]
		info = append(info, genre)
	}
	if len(a.ReleaseDate) >= 4 {
		info = append(info, a.ReleaseDate[:4])
	}
	return model.Card{ID: r.ID, Kind: kind, Title: first(a.Name, extra.Attributes.Name, "未命名"), Artist: first(a.ArtistName, a.CuratorName, extra.Attributes.ArtistName),
		Cover: first(a.cover(), extra.Attributes.cover()), URL: share{kind, r.ID, country, lib}.link(),
		Released: first(a.ReleaseDate, extra.Attributes.ReleaseDate), Added: a.DateAdded, Modified: a.LastModifiedDate, Genre: genre,
		PlaylistArt: r.playlistArt(), Detail: strings.Join(info, " · "), Count: max(a.TrackCount, extra.Attributes.TrackCount)}, true
}

func (r resource) track(country string, parent resource) (model.Track, bool) {
	if r.Type != "songs" && r.Type != "library-songs" {
		return model.Track{}, false
	}
	libraryID := ""
	if r.Type == "library-songs" && safeID.MatchString(r.ID) {
		libraryID = r.ID
	}
	original := r.Attributes
	if extra, ok := r.related(); r.Type == "library-songs" && ok && extra.Type == "songs" {
		r = extra
	}
	a := r.Attributes
	code := r.ID
	if !catalogID.MatchString(code) && a.PlayParams != nil && catalogID.MatchString(a.PlayParams.CatalogID) {
		code = a.PlayParams.CatalogID
	}
	if !safeID.MatchString(code) {
		return model.Track{}, false
	}
	t := model.Track{ID: code, LibraryID: libraryID, Released: first(a.ReleaseDate, original.ReleaseDate, parent.Attributes.ReleaseDate), Added: original.DateAdded, Title: first(a.Name, original.Name, "未命名"), Artist: first(a.ArtistName, original.ArtistName, parent.Attributes.ArtistName),
		Album: first(a.AlbumName, original.AlbumName), Cover: first(a.cover(), original.cover(), parent.Attributes.cover()),
		Region: country, Seconds: a.DurationInMillis / 1000, Number: a.TrackNumber, Disc: a.DiscNumber,
		Available: catalogID.MatchString(code) && a.PlayParams != nil && !a.IsPrerelease}
	for _, candidate := range []attrs{a, original, parent.Attributes} {
		if candidate.Artwork.Width > 0 && candidate.Artwork.Height > 0 && candidate.cover() == t.Cover {
			t.ArtWidth, t.ArtHeight = candidate.Artwork.Width, candidate.Artwork.Height
			break
		}
	}
	if parent.Type == "albums" || parent.Type == "library-albums" {
		t.Album = first(t.Album, parent.Attributes.Name)
	}
	if parent.Type == "albums" && catalogID.MatchString(parent.ID) {
		t.AlbumURL = share{"album", parent.ID, country, false}.link()
	}
	if t.Disc == 0 {
		t.Disc = 1
	}
	if catalogID.MatchString(code) {
		t.URL = share{"song", code, country, false}.link()
	}
	if album, e := parseLink(strings.SplitN(a.URL, "?", 2)[0]); e == nil && album.kind == "album" && !album.library && t.AlbumURL == "" {
		album.country = country
		t.AlbumURL = album.link()
	}
	if t.AlbumURL == "" {
		for _, rel := range r.Relationships["albums"].Data {
			if catalogID.MatchString(rel.ID) {
				t.AlbumURL = share{"album", rel.ID, country, false}.link()
				break
			}
		}
	}
	for _, item := range a.Previews {
		if t.Preview = safeMedia(item.URL); t.Preview != "" {
			break
		}
	}
	traits := map[string]bool{}
	for _, tag := range a.AudioTraits {
		traits[tag] = true
	}
	switch {
	case traits["hi-res-lossless"]:
		t.Info = "Hi-Res"
	case traits["lossless"]:
		t.Info = "无损"
	case traits["atmos"]:
		t.Info = "Atmos"
	}
	return t, true
}

func addItems(p *model.Page, items []resource, parent resource) {
	for _, r := range items {
		if t, ok := r.track(p.Region, parent); ok {
			p.Songs = append(p.Songs, t)
			continue
		}
		if x, ok := r.card(p.Region); ok {
			switch x.Kind {
			case "artist":
				p.Artists = append(p.Artists, x)
			case "album":
				p.Albums = append(p.Albums, x)
			case "playlist":
				p.Playlists = append(p.Playlists, x)
			case "music-video":
				p.Videos = append(p.Videos, x)
			}
		}
	}
}
func nextOffset(next string, offset int) int {
	u, e := url.Parse(next)
	if e != nil || u.User != nil || (u.Host != "" && u.Host != "amp-api.music.apple.com" && u.Host != "api.music.apple.com") || (u.Scheme != "" && u.Scheme != "https") {
		return 0
	}
	n, e := strconv.Atoi(u.Query().Get("offset"))
	if e != nil || n <= offset || n > 1000000 {
		return 0
	}
	return n
}
func page(kind, region string) model.Page {
	return model.Page{Kind: kind, Region: region, Next: map[string]int{}}
}
func (s section) appendTo(p *model.Page, k string, offset int) {
	addItems(p, s.Data, resource{})
	if n := nextOffset(s.Next, offset); n > 0 {
		p.Next[k] = n
	}
}
func paging(limit, offset int) url.Values {
	return url.Values{"limit": {strconv.Itoa(limit)}, "offset": {strconv.Itoa(offset)}}
}
