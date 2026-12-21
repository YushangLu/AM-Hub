package catalog

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"

	"github.com/YushangLu/AM-Hub/internal/model"
)

// A library playlist may have neither artwork nor a catalog counterpart.
func (r resource) playlistArt() *model.PlaylistArt {
	if r.Type != "library-playlists" || !validPlaylistID(r.ID) {
		return nil
	}
	a := &model.PlaylistArt{ID: r.ID, Revision: r.Attributes.LastModifiedDate}
	cat, _ := r.related()
	for _, v := range []string{r.Attributes.cover(), cat.Attributes.cover()} {
		if v != "" && !slices.Contains(a.Direct, v) {
			a.Direct = append(a.Direct, v)
		}
	}
	addSamples(a, r.Relationships["tracks"].Data)
	return a
}

func validPlaylistID(id string) bool { return safeID.MatchString(id) && !strings.Contains(id, "..") }

func addSamples(a *model.PlaylistArt, rows []resource) {
	for _, r := range rows {
		if len(a.Samples) >= 8 {
			return
		}
		cat, _ := r.related()
		src := first(cat.Attributes.cover(), r.Attributes.cover())
		if src == "" {
			for _, album := range r.Relationships["albums"].Data {
				if src = album.Attributes.cover(); src != "" {
					break
				}
			}
		}
		if src != "" && !slices.Contains(a.Samples, src) {
			a.Samples = append(a.Samples, src)
		}
	}
}

// LibrarySession is an opaque generation, never a credential.
func (c *Client) LibrarySession() (uint64, bool) {
	s, v := c.current()
	return v, s.signed()
}

func (c *Client) artworkRequest(ctx context.Context, id string, version uint64, tracks bool) (response, error) {
	if !validPlaylistID(id) {
		return response{}, errors.New("无效的歌单编号")
	}
	if v, ok := c.LibrarySession(); !ok || v != version {
		return response{}, ErrSignIn
	}
	path := "/v1/me/library/playlists/" + id
	args := url.Values{"include": {"catalog,tracks"}}
	if tracks {
		path += "/tracks"
		args = url.Values{"include": {"catalog"}, "limit": {"16"}}
	}
	data, err := c.read(ctx, path, args)
	if !tracks && errors.Is(err, errBadRequest) {
		// Some storefronts reject expansion of the tracks relationship.
		if v, ok := c.LibrarySession(); !ok || v != version {
			return response{}, ErrSignIn
		}
		data, err = c.read(ctx, path, url.Values{"include": {"catalog"}})
	}
	if v, ok := c.LibrarySession(); !ok || v != version {
		return response{}, ErrSignIn
	}
	return data, err
}

func (c *Client) PlaylistArtwork(ctx context.Context, id string, version uint64) (*model.PlaylistArt, error) {
	data, err := c.artworkRequest(ctx, id, version, false)
	if err != nil {
		return nil, err
	}
	if len(data.Data) == 1 && data.Data[0].ID == id {
		if a := data.Data[0].playlistArt(); a != nil {
			tracks := data.Data[0].Relationships["tracks"]
			// An explicit empty relationship is different from an omitted one.
			a.Complete = tracks.Data != nil && len(tracks.Data) == 0 && tracks.Next == ""
			return a, nil
		}
	}
	return nil, errors.New("未收到歌单详情")
}

// Never page a whole playlist just for a thumbnail.
func (c *Client) PlaylistSamples(ctx context.Context, id string, version uint64) ([]string, error) {
	data, err := c.artworkRequest(ctx, id, version, true)
	if err != nil {
		return nil, err
	}
	var a model.PlaylistArt
	addSamples(&a, data.Data)
	return a.Samples, nil
}
