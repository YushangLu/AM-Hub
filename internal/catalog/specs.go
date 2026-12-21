package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/YushangLu/AM-Hub/internal/model"
)

var audioGroup = regexp.MustCompile(`(?i)(?:^|[:,])AUDIO="([^"]+)"`)
var alacGroup = regexp.MustCompile(`^audio-alac-(?:stereo-)?([0-9]{4,6})-(16|24)$`)
var stereoGroup = regexp.MustCompile(`^audio-stereo-([0-9]{2,3})(?:-|$)`)
var noSpecs = errors.New("未提供规格")
var localManifest = &http.Client{Timeout: 6 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 3, IdleConnTimeout: 30 * time.Second}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// The manifest advertises available renditions. Never fetch the audio,
// retain its URL, or pass a credential to the media host.
func (c *Client) manifestSpecs(ctx context.Context, location string) (string, error) {
	if safeMedia(location) == "" {
		return "", noSpecs
	}
	req, e := http.NewRequestWithContext(ctx, "GET", location, nil)
	if e != nil {
		return "", noSpecs
	}
	client := *c.http
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) > 3 || safeMedia(next.URL.String()) == "" {
			return http.ErrUseLastResponse
		}
		return nil
	}
	res, e := client.Do(req)
	if e != nil {
		return "", errors.New("清单连接失败")
	}
	defer res.Body.Close()
	if res.StatusCode == 429 {
		return "", ErrRateLimited
	}
	if res.StatusCode != 200 {
		return "", noSpecs
	}
	body, e := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if e != nil {
		return "", errors.New("清单读取失败")
	}
	return parseSpecs(string(body))
}

func parseSpecs(body string) (string, error) {
	if !strings.HasPrefix(strings.TrimSpace(body), "#EXTM3U") {
		return "", noSpecs
	}
	var variants []int
	seen := map[int]bool{}
	aac := 0
	spatial := false
	for _, line := range strings.Split(body, "\n") {
		if !strings.HasPrefix(line, "#EXT-X-STREAM-INF:") {
			continue
		}
		m := audioGroup.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		group := strings.ToLower(m[1])
		if x := alacGroup.FindStringSubmatch(group); x != nil {
			hz, _ := strconv.Atoi(x[1])
			bits, _ := strconv.Atoi(x[2])
			key := hz*100 + bits
			if hz >= 8000 && hz <= 384000 && !seen[key] {
				variants = append(variants, key)
				seen[key] = true
			}
		} else if x := stereoGroup.FindStringSubmatch(group); x != nil {
			bitrate, _ := strconv.Atoi(x[1])
			aac = max(aac, bitrate)
		} else if strings.Contains(group, "atmos") {
			spatial = true
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(variants)))
	var parts []string
	if len(variants) > 0 {
		for i, v := range variants {
			s := fmt.Sprintf("%d 位 / %g kHz", v%100, float64(v/100)/1000)
			if i == 0 {
				s = "ALAC " + s
			}
			parts = append(parts, s)
		}
	}
	if aac > 0 {
		parts = append(parts, fmt.Sprintf("AAC %d kbps", aac))
	}
	if spatial {
		parts = append(parts, "Atmos")
	}
	if len(parts) == 0 {
		return "", noSpecs
	}
	return strings.Join(parts, " · "), nil
}

func localMaster(ctx context.Context, id string, port int) (string, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("http://127.0.0.1:%d/m3u8?adamId=%s", port, id), nil)
	if e != nil {
		return "", noSpecs
	}
	r, e := localManifest.Do(req)
	if e != nil {
		return "", noSpecs
	}
	defer r.Body.Close()
	var v struct {
		Code int
		Data struct{ M3U8 string }
	}
	if r.StatusCode == 429 {
		return "", ErrRateLimited
	}
	if r.StatusCode != 200 || json.NewDecoder(io.LimitReader(r.Body, 65536)).Decode(&v) != nil {
		return "", noSpecs
	}
	switch v.Code {
	case 429:
		return "", ErrRateLimited
	case 401, 403:
		return "", ErrUnauthorized
	}
	if v.Code != 0 || v.Data.M3U8 == "" {
		return "", noSpecs
	}
	return v.Data.M3U8, nil
}

func (c *Client) TrackSpecs(ctx context.Context, t model.Track, port int) (string, error) {
	if !catalogID.MatchString(t.ID) || !countryRE.MatchString(t.Region) {
		return "", errors.New("缺少公开曲目编号")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if port >= 1024 && port <= 65535 {
		u, e := localMaster(ctx, t.ID, port)
		if e == nil {
			if s, err := c.manifestSpecs(ctx, u); err == nil || errors.Is(err, ErrRateLimited) {
				return s, err
			}
		} else if errors.Is(e, ErrRateLimited) || errors.Is(e, ErrUnauthorized) {
			return "", e
		}
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	response, e := c.read(ctx, "/v1/catalog/"+t.Region+"/songs/"+t.ID, url.Values{"extend": {"extendedAssetUrls"}})
	if e != nil {
		return "", e
	}
	if len(response.Data) != 1 || response.Data[0].ID != t.ID {
		return "", noSpecs
	}
	return c.manifestSpecs(ctx, response.Data[0].Attributes.ExtendedAssetURLs.EnhancedHLS)
}
