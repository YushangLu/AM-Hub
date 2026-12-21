package engine

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"github.com/YushangLu/AM-Hub/internal/model"
)

var disconnected = errors.New("播放流已断开，请检查服务登录、订阅地区或更新 AMDL")

type cursor struct {
	id   uint32
	w    *io.PipeWriter
	meta chan float64
}
type Live struct {
	mu                    sync.Mutex
	current               *cursor
	seq                   uint32
	stdin                 io.WriteCloser
	cancel                context.CancelFunc
	done                  chan struct{}
	closing               bool
	failure               error
	rate, bits            int
	fallback              bool
	requestedAtmos, atmos bool
	kbps                  int
}

// OpenStream starts one private worker per song. A seek reuses the session
// and sends only a new position. The audio never goes through a local URL.
func OpenStream(ctx context.Context, t model.Track, port int) (*Live, error) {
	return OpenAudio(ctx, t, port, 0)
}
func OpenAudio(ctx context.Context, t model.Track, port, ceiling int) (*Live, error) {
	return OpenSelected(ctx, t, port, AudioPreference{Ceiling: ceiling})
}

type AudioPreference struct {
	Ceiling int
	Atmos   bool
}

func OpenSelected(ctx context.Context, t model.Track, port int, pref AudioPreference) (*Live, error) {
	s, e := songSource(t)
	if e != nil {
		return nil, e
	}
	if port < 1024 || port > 65535 {
		return nil, errors.New("服务端口无效")
	}
	binary, e := program("amdl")
	if e != nil {
		return nil, e
	}
	child, cancel := context.WithCancel(ctx)
	args := []string{"--musicdl-live", s.id, strconv.Itoa(port)}
	if pref.Atmos {
		args = append(args, "atmos")
	} else if pref.Ceiling != 0 {
		args = append(args, strconv.Itoa(pref.Ceiling))
	}
	cmd := exec.CommandContext(child, binary, args...)
	quiet(cmd)
	in, e := cmd.StdinPipe()
	if e != nil {
		cancel()
		return nil, e
	}
	out, e := cmd.StdoutPipe()
	if e != nil {
		in.Close()
		cancel()
		return nil, e
	}
	if e = cmd.Start(); e != nil {
		in.Close()
		out.Close()
		cancel()
		return nil, errors.New("无法启动流式播放组件")
	}
	l := &Live{requestedAtmos: pref.Atmos, stdin: in, cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(l.done)
		l.route(out)
		in.Close()
		out.Close()
		waitErr := cmd.Wait()
		cancel()
		l.mu.Lock()
		l.failure = streamError(waitErr)
		l.closing = true
		if c := l.current; c != nil {
			c.w.CloseWithError(disconnected)
		}
		l.mu.Unlock()
	}()
	return l, nil
}
func streamError(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if msg := map[int]string{
			21: "播放服务未返回音源，请重试或检查服务连接",
			22: "无法读取播放清单，请检查网络后重试",
			23: "播放清单格式不受支持",
			24: "未取得播放授权，请检查服务登录和订阅",
			25: "无法识别音频时间轴",
			26: "无法读取音频开头，请检查网络后重试",
			27: "播放请求未获授权，请重新登录播放服务",
			28: "服务未返回这首歌的音源，请检查网页版内容限制或重试",
			30: "没有符合当前上限的 ALAC 音轨，已保持仅限无损",
			31: "无法获取无损播放清单，请稍后重试",
			29: "播放请求过于频繁，请稍后重试",
		}[exit.ExitCode()]; msg != "" {
			return errors.New(msg)
		}
	}
	return disconnected
}
func (l *Live) Close() {
	l.cancel()
	l.mu.Lock()
	l.closing = true
	if l.current != nil {
		l.current.w.CloseWithError(context.Canceled)
	}
	l.mu.Unlock()
	<-l.done
}
func (l *Live) route(out io.Reader) {
	var header [8]byte
	data := make([]byte, 32768)
	for {
		if _, e := io.ReadFull(out, header[:]); e != nil {
			return
		}
		id, n := binary.LittleEndian.Uint32(header[:4]), binary.LittleEndian.Uint32(header[4:])
		l.mu.Lock()
		c := l.current
		l.mu.Unlock()
		match := c != nil && c.id == id
		switch n {
		case 0xfffffffd:
			if _, e := io.ReadFull(out, data[:8]); e != nil {
				return
			}
			l.mu.Lock()
			if l.current == c && match {
				l.rate = int(binary.LittleEndian.Uint32(data[:]))
				l.bits = int(data[4])
				l.fallback = data[5]&1 != 0
				l.atmos = data[5]&2 != 0
				l.kbps = int(binary.LittleEndian.Uint16(data[6:]))
			}
			l.mu.Unlock()
		case 0xfffffffe:
			if _, e := io.ReadFull(out, data[:8]); e != nil {
				return
			}
			if match {
				select {
				case c.meta <- math.Float64frombits(binary.LittleEndian.Uint64(data[:8])):
				default:
				}
			}
		case 0xffffffff:
			if match {
				c.w.CloseWithError(disconnected)
			}
		case 0:
			if match {
				c.w.Close()
			}
		default:
			if int64(n) > int64(len(data)) {
				return
			}
			if _, e := io.ReadFull(out, data[:n]); e != nil {
				return
			}
			if match {
				c.w.Write(data[:n])
			}
		}
	}
}

// Metadata is announced by the worker before each seek's preroll frame.
func (l *Live) Spatial() (requested, active bool, kbps int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.requestedAtmos, l.atmos, l.kbps
}
func (l *Live) Format() (int, int, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.rate, l.bits, l.fallback
}

// Open returns the requested fragment stream and the amount of preroll to trim.
func (l *Live) Open(ctx context.Context, seconds float64) (io.ReadCloser, float64, error) {
	l.mu.Lock()
	if l.closing || ctx.Err() != nil {
		e := l.failure
		l.mu.Unlock()
		if e == nil {
			e = disconnected
		}
		return nil, 0, e
	}
	if prev := l.current; prev != nil {
		prev.w.CloseWithError(context.Canceled)
	}
	l.seq++
	r, w := io.Pipe()
	c := &cursor{id: l.seq, w: w, meta: make(chan float64, 1)}
	l.current = c
	var req [12]byte
	binary.LittleEndian.PutUint32(req[:4], c.id)
	binary.LittleEndian.PutUint64(req[4:], math.Float64bits(seconds))
	_, err := l.stdin.Write(req[:])
	l.mu.Unlock()
	if err != nil {
		r.Close()
		return nil, 0, disconnected
	}
	context.AfterFunc(ctx, func() { r.CloseWithError(ctx.Err()) })
	timer := time.NewTimer(22 * time.Second)
	defer timer.Stop()
	select {
	case skip := <-c.meta:
		return r, skip, nil
	case <-l.done:
		err = l.failure
	case <-timer.C:
		err = errors.New("获取音频超时，请检查播放服务")
	case <-ctx.Done():
		err = ctx.Err()
	}
	r.Close()
	return nil, 0, err
}
