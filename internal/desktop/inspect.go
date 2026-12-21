package desktop

import (
	"context"
	"errors"
	"fmt"
	"github.com/YushangLu/AM-Hub/internal/catalog"
	"github.com/YushangLu/AM-Hub/internal/model"
	"strings"
	"sync"
	"sync/atomic"
)

type albumCheck struct {
	cancel       context.CancelFunc
	serial       uint64
	rows         []action
	done, failed int
}

func (a *albumCheck) caption() string {
	n := len(a.rows)
	if n == 0 {
		return "专辑没有可检查的歌曲"
	}
	if a.done < n {
		return fmt.Sprintf("正在读取音轨  %d / %d", a.done, n)
	}
	if a.failed > 0 {
		return fmt.Sprintf("已查到 %d 首，%d 首暂不可用", n-a.failed, a.failed)
	}
	return fmt.Sprintf("已检查 %d 首 · 按采样率从高到低显示", n)
}
func (u *UI) stopInspect() {
	if u.inspect.cancel != nil {
		u.inspect.cancel()
	}
	u.inspect = albumCheck{serial: u.inspect.serial + 1}
}
func (u *UI) inspectActions() []action {
	a := &u.inspect
	if len(a.rows) == 0 {
		return []action{{"reload", "刷新专辑", "", func() { u.navigate("refresh", "") }}}
	}
	if a.done == len(a.rows) && a.failed > 0 {
		return append([]action{{"reload", "重试未查到的音轨", "", func() { u.pop("inspect"); u.runInspect(u.screen.Data, true) }}}, a.rows...)
	}
	return a.rows
}

func (u *UI) inspectAlbum(p Page) {
	u.pop("inspect")
	u.runInspect(p, false)
}

func (u *UI) runInspect(p Page, retry bool) {
	previous := u.inspect.rows
	u.stopInspect()
	ctx, cancel := context.WithCancel(u.ctx)
	a := &u.inspect
	a.cancel = cancel
	seq := a.serial
	a.rows = make([]action, len(p.Songs))
	jobs := make(chan int, len(p.Songs))
	for i, t := range p.Songs {
		if retry && i < len(previous) && previous[i].icon == "audio" {
			a.rows[i] = previous[i]
			a.done++
			continue
		}
		a.rows[i] = action{"disc", fmt.Sprintf("%02d   %s", i+1, t.Title), "等待读取", nil}
		jobs <- i
	}
	close(jobs)
	port := 0
	if u.portState != "" {
		port = u.db.Preferences.Port
	}
	u.workers.Add(1)
	go func() {
		defer u.workers.Done()
		defer cancel()
		scanTracks(ctx, p.Songs, jobs, port, u.client.TrackSpecs, func(index int, detail string, failed bool) {
			u.post(func() {
				if u.drawer != "inspect" || u.inspect.serial != seq {
					return
				}
				row := &u.inspect.rows[index]
				row.icon = "audio"
				row.detail = detail
				if failed {
					row.icon = "info"
					u.inspect.failed++
				}
				u.inspect.done++
			})
		})
	}()
}

func scanTracks(ctx context.Context, tracks []model.Track, jobs <-chan int, port int, fetch func(context.Context, T, int) (string, error), publish func(int, string, bool)) {
	var limited atomic.Bool
	var workers sync.WaitGroup
	for range min(3, len(tracks)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for i := range jobs {
				if ctx.Err() != nil {
					return
				}
				if limited.Load() {
					publish(i, "请求频繁，稍后重试", true)
					continue
				}
				t := tracks[i]
				s, e := fetch(ctx, t, port)
				if e != nil {
					s = e.Error()
					if errors.Is(e, context.DeadlineExceeded) {
						s = "读取超时"
					}
					if t.Info != "" && !strings.Contains(s, t.Info) {
						s = t.Info + " · " + s
					}
				}
				if ctx.Err() != nil {
					return
				}
				publish(i, s, e != nil)
				if errors.Is(e, catalog.ErrRateLimited) {
					limited.Store(true)
				}
			}
		}()
	}
	workers.Wait()

}
