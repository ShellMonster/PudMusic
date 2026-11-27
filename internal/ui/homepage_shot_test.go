// 探索首页 Discover 的画面验收。
//
//	BIU_SHOT_DIR=/some/dir go test ./internal/ui/ -run TestRenderHomeShots
package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/imgcache"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/list"
)

// synthCoverJPEG 是第 seed 张合成封面：一块带对角渐变的方图，每个 seed 一种色相。
func synthCoverJPEG(seed int) []byte {
	const n = 480
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	hue := float64(seed*47%360) / 360
	r0, g0, b0 := hsv(hue, 0.55, 0.78)
	r1, g1, b1 := hsv(hue+0.08, 0.7, 0.25)
	for y := range n {
		for x := range n {
			t := float64(x+y) / float64(2*n)
			img.Set(x, y, color.RGBA{
				R: uint8(float64(r0)*(1-t) + float64(r1)*t),
				G: uint8(float64(g0)*(1-t) + float64(g1)*t),
				B: uint8(float64(b0)*(1-t) + float64(b1)*t), A: 255})
		}
	}
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80})
	return buf.Bytes()
}

// hsv 把 h∈[0,1)、s、v∈[0,1] 换成 0–255 的 RGB。
func hsv(h, s, v float64) (r, g, b uint8) {
	h -= float64(int(h))
	i := int(h * 6)
	f := h*6 - float64(i)
	p, q, t := v*(1-s), v*(1-f*s), v*(1-(1-f)*s)
	var rr, gg, bb float64
	switch i % 6 {
	case 0:
		rr, gg, bb = v, t, p
	case 1:
		rr, gg, bb = q, v, p
	case 2:
		rr, gg, bb = p, v, t
	case 3:
		rr, gg, bb = p, q, v
	case 4:
		rr, gg, bb = t, p, v
	default:
		rr, gg, bb = v, p, q
	}
	return uint8(rr * 255), uint8(gg * 255), uint8(bb * 255)
}

// homeShotSongs 造 n 首合成歌：歌名「<prefix> N」，封面指向本机那台服务。
func homeShotSongs(prefix, base string, n int, plays int64) []list.Music {
	out := make([]list.Music, n)
	for i := range out {
		id := prefix + strconv.Itoa(i+1)
		out[i] = list.Music{
			ID: id, Title: prefix + " " + strconv.Itoa(i+1), Owner: "示例歌手 " + strconv.Itoa(i%7+1),
			Cover: base + "/c/" + strconv.Itoa(len(prefix)*13+i) + ".jpg", View: plays - int64(i)*plays/int64(2*n),
			Duration: time.Duration(180+i*7) * time.Second,
			PubTime:  time.Now().AddDate(0, 0, -(i%9 + 1)),
			Item:     app.Item{Title: prefix + " " + strconv.Itoa(i+1), Bvid: "BV1shot" + id},
		}
	}
	return out
}

// TestRenderHomeShots 把探索首页存成 PNG（浅色/深色 × 宽屏/窄屏）。
func TestRenderHomeShots(t *testing.T) {
	dir := os.Getenv("BIU_SHOT_DIR")
	if dir == "" {
		t.Skip("设 BIU_SHOT_DIR 才会存图")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seed, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/c/"), ".jpg"))
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(synthCoverJPEG(seed))
	}))
	defer srv.Close()

	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, sz := range []struct {
			w, h int
			tag  string
		}{{1280, 900, "wide"}, {760, 1200, "narrow"}} {
			name := fmt.Sprintf("%s-home-%s", theme, sz.tag)
			t.Run(name, func(t *testing.T) {
				b := newTestShell(t, systemIsDark(dark), at(sz.w, sz.h))
				s, tt := b.s, b.tt
				cache := imgcache.New(imgcache.Options{Client: srv.Client()})
				cache.AddWake(func() {})
				t.Cleanup(cache.Close)
				s.home.cache = cache
				s.home.loads.selfMid = func() int64 { return 7 }
				s.home.SetSongs(homeShotSongs("推荐", srv.URL, 6, 400000),
					homeShotSongs("榜上", srv.URL, 10, 3000000),
					homeShotSongs("新歌", srv.URL, 8, 90000),
					homeShotSongs("最近", srv.URL, 6, 0))
				s.app.FavoritesOf().Replace(app.FavoritesCreated, []app.Favorite{
					{ID: 1, Title: "深夜循环 · City Pop", MediaCount: 9},
					{ID: 2, Title: "2026 精选现场", MediaCount: 24},
				}, nil)
				for range 6 {
					homeFrame(tt)
					time.Sleep(40 * time.Millisecond)
				}
				settleHome(tt)
				save(t, dir, name+".png", tt)
			})
		}
	}
}
