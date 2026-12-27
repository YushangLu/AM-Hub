package desktop

import (
	"context"
	"fmt"
	"time"

	"github.com/YushangLu/AM-Hub/internal/catalog"
)

func selectionID(t T) string {
	if t.LibraryID != "" {
		return t.LibraryID
	}
	return ident(t)
}
func (u *UI) rowMenu(t T) {
	u.trackMenu(t)
	u.panel.playlistRow = u.screen.Data.Editable && u.screen.Data.Kind == "playlist" && t.LibraryID != ""
}

func (u *UI) confirmRemoval(tracks []T) {
	if u.removing {
		u.notify("正在同步歌单")
		return
	}
	p := u.screen.Data
	ids, n, e := catalog.RemovalCounts(p, tracks)
	if e != nil {
		u.fail(e)
		return
	}
	if v, ok := u.client.LibrarySession(); !ok || v != p.LibraryVersion {
		u.notify("连接已变化，请刷新歌单后重试")
		return
	}
	msg := fmt.Sprintf("从「%s」移出 %d 首歌曲。保留资料库和下载文件。", p.Title, n)
	if len(ids) == 1 {
		msg = "仅从此歌单移出「" + tracks[0].Title + "」。保留资料库和下载文件。"
	}
	if n > len(ids) {
		msg = fmt.Sprintf("包含重复条目，将从此歌单移出全部 %d 条记录。保留资料库和下载文件。", n)
	}
	u.confirm("移出歌单", msg, func() {
		if u.removing || u.screen.Data.URL != p.URL {
			return
		}
		u.removing = true
		u.notify("正在同步歌单…")
		u.workers.Add(1)
		go func() {
			defer u.workers.Done()
			ctx, stop := context.WithTimeout(u.ctx, 2*time.Minute)
			defer stop()
			updated, err := u.client.RemovePlaylistTracks(ctx, p, tracks)
			u.post(func() {
				u.removing = false
				if v, ok := u.client.LibrarySession(); !ok || v != p.LibraryVersion {
					return
				}
				if updated.PlaylistArt != nil && updated.URL == p.URL {
					u.playlistImages.drop(p.PlaylistArt.ID)
					refresh := func(s *screen) {
						if s.Data.URL == p.URL && s.Data.LibraryVersion == p.LibraryVersion {
							s.Data = updated
							if len(updated.Songs) == 0 {
								s.Offset = 0
							}
						}
						for i, card := range s.Data.Playlists {
							if card.ID == p.PlaylistArt.ID {
								s.Data.Playlists[i].PlaylistArt = updated.PlaylistArt
								s.Data.Playlists[i].Cover = updated.Cover
							}
						}
					}
					refresh(&u.screen)
					u.sortedCards = cardView{}
					for j := range u.history {
						refresh(&u.history[j])
					}
					for j := range u.future {
						refresh(&u.future[j])
					}
					if u.screen.Data.URL == p.URL {
						u.shownSource = nil
						u.shown = nil
						u.selecting = false
						u.selected = map[string]bool{}
					}
				}
				if err != nil {
					u.fail(err)
					return
				}
				u.notify(fmt.Sprintf("已从歌单移出 %d 首", n))
			})
		}()
	})
}
