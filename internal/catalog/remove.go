package catalog

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/YushangLu/AM-Hub/internal/model"
)

var ownPlaylist = regexp.MustCompile(`^p\.[a-zA-Z0-9_-]{1,140}$`)
var librarySong = regexp.MustCompile(`^i\.[a-zA-Z0-9_-]{1,140}$`)
var errListChanged = errors.New("歌单内容已变化，请刷新后再选")

// All occurrences of the same library ID are affected. Count before asking
// for confirmation and check the same counts again just before writing.
func RemovalCounts(p model.Page, tracks []model.Track) (map[string]int, int, error) {
	ref, e := parseLink(p.URL)
	if e != nil || !p.Editable || !ref.library || ref.kind != "playlist" || !ownPlaylist.MatchString(ref.id) || p.PlaylistArt == nil || p.PlaylistArt.ID != ref.id {
		return nil, 0, errors.New("仅可编辑自己有权限的歌单")
	}
	ids := map[string]int{}
	for _, t := range tracks {
		if !librarySong.MatchString(t.LibraryID) {
			return nil, 0, errors.New("缺少歌单内的歌曲编号，请刷新后重试")
		}
		ids[t.LibraryID] = 0
	}
	if len(ids) == 0 || len(ids) > 100 {
		return nil, 0, errors.New("一次请选择 1 至 100 首歌曲")
	}
	total := 0
	for _, t := range p.Songs {
		if _, ok := ids[t.LibraryID]; ok {
			ids[t.LibraryID]++
			total++
		}
	}
	for _, n := range ids {
		if n == 0 {
			return nil, 0, errListChanged
		}
	}
	return ids, total, nil
}

// Do not retry a mutation after a timeout. Read the playlist back before
// reporting success, including when the server accepted the write with 204.
func (c *Client) RemovePlaylistTracks(ctx context.Context, p model.Page, tracks []model.Track) (model.Page, error) {
	var empty model.Page
	ids, _, e := RemovalCounts(p, tracks)
	if e != nil {
		return empty, e
	}
	version := p.LibraryVersion
	read := func() (model.Page, error) {
		if v, ok := c.LibrarySession(); !ok || v != version {
			return empty, ErrSignIn
		}
		q, e := c.Browse(ctx, p.URL, p.Region, "", 0)
		if e != nil {
			return empty, e
		}
		if q.LibraryVersion != version || !q.Editable || q.PlaylistArt == nil || q.PlaylistArt.ID != p.PlaylistArt.ID {
			return empty, errListChanged
		}
		return q, nil
	}
	before, e := read()
	if e != nil {
		return empty, e
	}
	counts, _, e := RemovalCounts(before, tracks)
	if e != nil {
		return before, e
	}
	for id, n := range ids {
		if counts[id] != n {
			return before, errListChanged
		}
	}
	path := "/v1/me/library/playlists/" + p.PlaylistArt.ID + "/tracks"
	pending := len(ids)
	for _, t := range tracks {
		id := t.LibraryID
		if ids[id] == 0 {
			continue
		}
		q := url.Values{"ids[library-songs]": {id}, "mode": {"all"}}
		err := c.callVersion(ctx, http.MethodDelete, path, q, nil, nil, &version)
		if err != nil {
			if errors.Is(err, ErrUnauthorized) {
				err = errors.New("Apple Music 未允许编辑此歌单")
			}
			if pending < len(ids) {
				err = fmt.Errorf("已提交 %d 首，其余未完成。%w", len(ids)-pending, err)
			}
			latest, _ := read()
			return latest, err
		}
		ids[id] = 0
		pending--
	}
	var latest model.Page
	for _, delay := range []time.Duration{0, 450 * time.Millisecond, 1200 * time.Millisecond, 2300 * time.Millisecond} {
		if delay > 0 {
			select {
			case <-ctx.Done():
				return latest, ctx.Err()
			case <-time.After(delay):
			}
		}
		q, err := read()
		if err != nil {
			return latest, errors.New("已提交移除，请稍后刷新歌单核对")
		}
		latest = q
		remaining := false
		for _, row := range latest.Songs {
			if _, ok := ids[row.LibraryID]; ok {
				remaining = true
				break
			}
		}
		if !remaining {
			return latest, nil
		}
	}
	return latest, errors.New("歌单尚未同步，请稍后刷新核对")
}
