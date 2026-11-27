// 动态红点那一组：位置、点过之后不再冒出来、没登录时一个请求都不发。
//
// ⚠️ 这一组有几条走的是**真的**那一趟（后台 goroutine + 假 B 站），不是把问的
// 那一只换掉：红点坏掉的症状是「那个点不亮」，而「不亮」有三种原因——没问、
// 问了但没接上、接上了但那个点画在别处——只有真的跑一遍才分得开。
//
// ⚠️ **一个字都不许打真 B 站接口**：全部是本地假服务器。
package ui

import (
	"image/color"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	mygoui "github.com/egoist/mygo/ui"
)

// seenDynID 是假 B 站那儿的「此刻最新那条动态」的 id。
//
// ⚠️ **它是动态 id，不是时间戳**：B 站「有没有新动态」那个接口
// （/feed/all/update）的 update_baseline 要的就是它（社区文档：str、必填；
// 真实的返回长这样："954659517801431040"）。
const seenDynID = "954659517801431040"

// seenDynIDNew 是比 seenDynID 更新的一条动态的 id（动态 id 是雪花那一类的，
// 越大越新）。
const seenDynIDNew = "954659517801431041"

// feedBaselineLog 记下每一趟问 B 站时带的基线。
type feedBaselineLog struct {
	mu sync.Mutex
	// seen 是每一趟的基线（字符串）。
	seen []string
}

// add 记一趟。
func (l *feedBaselineLog) add(baseline string) {
	l.mu.Lock()
	l.seen = append(l.seen, baseline)
	l.mu.Unlock()
}

// count 是问了几趟。
func (l *feedBaselineLog) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.seen)
}

// at 拿第 i 趟的基线。
func (l *feedBaselineLog) at(i int) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if i >= len(l.seen) {
		return ""
	}
	return l.seen[i]
}

// has 报「有没有哪一趟带着这个基线」。
func (l *feedBaselineLog) has(baseline string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, s := range l.seen {
		if s == baseline {
			return true
		}
	}
	return false
}

// all 是问过的全部基线（给报错那句话用）。
func (l *feedBaselineLog) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.seen...)
}

// TestTheRedDotSitsOnTheTopRightOfTheIcon 验新版声学工作台侧栏「关注动态」导航行右侧的
// 6×6 主色未读圆点：既在精确尺寸（6×6）与右对齐位置（距行右沿 space.Px10、
// 垂直与行居中），又真的画上了精确 6×6 的主色像素。
func TestTheRedDotSitsOnTheTopRightOfTheIcon(t *testing.T) {
	s, tt := newLoggedInShell(t, "42")
	tt.SetFocused(true)
	fakeClockOn(s, fakeClockStart)
	// 假问：同步回话，说有 3 条没看过的。
	s.feed.ask = func(done func(int, error)) { done(3, nil) }

	tt.Frame()
	labelRect, ok := tt.Find("关注动态")
	if !ok {
		t.Fatalf("侧栏上没有「关注动态」那一项，文字有 %q", tt.Texts())
	}
	dot, ok := tt.Find("3 条新动态")
	if !ok {
		t.Fatalf("那个点没画出来，文字有 %q", tt.Texts())
	}

	// 定位「关注动态」整行按钮（RoleButton，而非内部文字框），用于校验圆点在导航行内的精确右对齐位置。
	var navRow mygoui.Rect
	foundRow := false
	for _, a := range tt.AccessAll() {
		if a.Role == mygoui.RoleButton && strings.Contains(a.Name, "关注动态") {
			navRow = a.Bounds
			foundRow = true
			break
		}
	}
	if !foundRow {
		t.Fatalf("无障碍树里没有「关注动态」导航行按钮")
	}

	// 1. 精确尺寸断言：布局框精确为 6×6（不容忍 ±1px，防止 7×7 圆点误过）。
	const wantSide = float32(6)
	if dot.W != wantSide || dot.H != wantSide {
		t.Errorf("未读点布局尺寸为 %.3f×%.3f，want %.0f×%.0f", dot.W, dot.H, wantSide, wantSide)
	}

	// 2. 精确位置断言：在「关注动态」导航行内部右侧，距行右沿 space.Px10（10px），垂直与行居中，且在文字右侧。
	gotX := dot.X + dot.W/2
	gotY := dot.Y + dot.H/2
	gotRight := dot.X + dot.W
	wantRight := navRow.X + navRow.W - float32(space.Px10)
	wantX := wantRight - wantSide/2
	wantY := navRow.Y + navRow.H/2
	if dot.X < labelRect.X+labelRect.W {
		t.Errorf("未读点 x=%.3f 落在「关注动态」文字（右沿 %.3f）里面，应在右侧", dot.X, labelRect.X+labelRect.W)
	}
	if gotRight != wantRight || gotX != wantX || gotY != wantY {
		t.Errorf("未读点右沿=%.3f 中心=(%.3f, %.3f)，want 右沿=%.3f 中心=(%.3f, %.3f)（导航行 %v，右内边距 %d，尺寸 %.0f×%.0f）",
			gotRight, gotX, gotY, wantRight, wantX, wantY, navRow, space.Px10, wantSide, wantSide)
	}

	// 3. 像素颜色与实际渲染尺寸断言：中心像素为主色，且相对行底色的渲染包围盒精确为 6×6。
	pal := tok.Of(BuildTheme(s.app.SettingsSnapshot(), false))
	want := pal.Accent
	img := tt.Image()
	got := img.RGBAAt(int(gotX), int(gotY))
	if wantA := (color.RGBA{R: want.R, G: want.G, B: want.B, A: 0xff}); got != wantA {
		t.Errorf("那个点的中心那个像素是 %v，want %v（主色）", got, wantA)
	}
	// 扫描圆点四周留白内的非底色像素（左右各有 10px 间距/内边距，上下在 36px 行高内居中，四周全是侧栏底色）。
	b := img.Bounds()
	x0 := max(b.Min.X, int(dot.X)-3)
	x1 := min(b.Max.X, int(dot.X+dot.W)+3)
	y0 := max(b.Min.Y, int(dot.Y)-3)
	y1 := min(b.Max.Y, int(dot.Y+dot.H)+3)
	bg := img.RGBAAt(x0, y0)
	minX, minY := x1, y1
	maxX, maxY := x0-1, y0-1
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if img.RGBAAt(x, y) != bg {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < minX || maxY < minY {
		t.Fatalf("未读点区域 [%d..%d, %d..%d] 内没有绘制像素", x0, x1, y0, y1)
	}
	const wantPixSide = 6
	pixW := maxX - minX + 1
	pixH := maxY - minY + 1
	if pixW != wantPixSide || pixH != wantPixSide {
		t.Errorf("未读点渲染像素包围盒为 %d×%d（[%d..%d, %d..%d]），want %d×%d",
			pixW, pixH, minX, maxX, minY, maxY, wantPixSide, wantPixSide)
	}
}

// TestTheRedDotDoesNotSwallowTheClicks 验**点那个看得见的红点**也有反应。
//
// ⚠️ **这一条是那个点画在按钮上面留下的坑**：MyGo 的命中链是「**最上面那个元素**
// + 它的祖先」（`mygo/ui/input.go` 的 appendHitChain），**兄弟不参与**——于是
// 那个点那 8×8 底下的按钮收不到指针事件，「动态」那一枚的右上角变成**死区**
// （点那个看得见的点没反应），指针停在它上面时按钮也不亮。
//
// 治法是给那个点一句 `PassThrough()`（指针穿过去，落到按钮上）。
func TestTheRedDotDoesNotSwallowTheClicks(t *testing.T) {
	s, tt := newLoggedInShell(t, "42")
	tt.SetFocused(true)
	fakeClockOn(s, fakeClockStart)
	s.feed.ask = func(done func(int, error)) { done(3, nil) }

	tt.Frame()
	dot, ok := tt.Find("3 条新动态")
	if !ok {
		t.Fatalf("那个点没画出来，文字有 %q", tt.Texts())
	}

	// ⚠️ **点那个点自己的正中心**：它压在按钮上面。
	tt.ClickAt(dot.X+dot.W/2, dot.Y+dot.H/2)
	if got := s.router.Path(); got != dynamicFeedPath {
		t.Errorf("点那个点之后在 %q，want %q（那个点把点击吃掉了）", got, dynamicFeedPath)
	}
}

// TestTheRedDotDoesNotComeBackAfterReadingIt 验「点进去清掉」真的清得掉。
//
// 这一条走的是**真的**那一趟：假 B 站按基线回答——基线是 0 就说「有 3 条没看过
// 的」，基线不是 0 就说「没有」（用户看过了）。
//
// ⚠️ **它量的是「基线往后挪了，而且挪成的是一条动态的 id」**：点一下之后，
// 应用层现拉一次动态流的第一页，拿它 `update_baseline` 里那个 id（= 此刻最新
// 那条动态）当基准；下一轮问的就是那个 id，于是 B 站说 0——那个点不会又冒出来。
//
// （上游 Biu 传的一直是 0，所以它清掉之后五分钟又回来：用户明明看过了。）
func TestTheRedDotDoesNotComeBackAfterReadingIt(t *testing.T) {
	b := newUIExplore(t)
	var log feedBaselineLog
	b.on("/x/polymer/web-dynamic/v1/feed/all/update", func(w http.ResponseWriter, r *http.Request) {
		baseline := r.URL.Query().Get("update_baseline")
		log.add(baseline)
		n := 0
		if baseline == "0" {
			n = 3
		}
		uiExploreJSON(w, 0, map[string]any{"update_num": n})
	})
	// 动态流那一页：它的返回里带着「更新基线」（= 最新那条动态的 id）。
	//
	// ⚠️ **没有它就拿不到基准**：B 站的 /feed/all/update 要的就是这个 id。
	b.on("/x/polymer/web-dynamic/v1/feed/all", func(w http.ResponseWriter, r *http.Request) {
		uiExploreJSON(w, 0, map[string]any{
			"items": []any{}, "offset": "", "has_more": false,
			"update_baseline": seenDynID,
		})
	})
	// 设置挂着：基线要落盘，而落盘走的是设置存储（见 internal/app/dynamicseen.go）。
	s, tt, a := newSpaceShell(t, b, true, "77", withSettings(app.Settings{}))
	clock := fakeClockOn(s, fakeClockStart)

	waitFrames(t, tt, "那个点出来了", func() bool { return tt.HasText("3 条新动态") })

	if err := tt.Click("关注动态"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("3 条新动态") {
		t.Errorf("看完动态那个点还在，文字有 %q", tt.Texts())
	}

	// ⚠️ **基线必须往后挪**，而且挪成的是**一条动态的 id**（不是什么时间戳：
	// 传错形状的话，B 站要么回错、要么当成「比它新的都算」——那个点就不对）。
	//
	// 判据是**这一趟问的基线是不是那个新值**，而不是「问了几趟」——点之前发出
	// 去的那一趟还带着 0（它发出去的时候用户还没看），那是应该的。
	//
	// ⚠️ **要等它落下来**：那一页的第一页是后台拉回来的，它落地的时候才把基准
	// 记上（见 dynamicfeed.go 的 adoptFeed）。
	waitFrames(t, tt, "基准记上了", func() bool { return a.DynamicBaseline() != "" })
	want := a.DynamicBaseline()
	if want != seenDynID {
		t.Errorf("基线是 %q，want %q（那是最新那条动态的 id，不是什么时间戳）", want, seenDynID)
	}

	// 下一轮。
	clock.Advance(wantFeedInterval)
	waitFrames(t, tt, "下一轮带着新基线问出去了", func() bool {
		return log.has(want) && !s.feed.busy
	})

	if tt.HasText("3 条新动态") {
		t.Errorf("看完动态之后那个点又回来了，文字有 %q", tt.Texts())
	}
}

// TestTheRedDotComesBackWhenNewDynamicsArrive 验「看过之后又有新动态 → 点会再亮」。
//
// 这一条是上一条的**另一半**：上一条量的是「点过之后那个点不再回来」（没有新动态
// 的时候它不该回来），这一条量的是「**有**新动态的时候它要回来」——不然就成了
// 「点一次就永远不亮了」。
//
// ⚠️ 假 B 站**每一趟都说「有 2 条没看过的」**：第一趟让点亮起来；点过之后那一趟
// （基线已经往后挪了）说的还是 2 —— 那就是「用户看过之后又有新的了」。
func TestTheRedDotComesBackWhenNewDynamicsArrive(t *testing.T) {
	b := newUIExplore(t)
	var log feedBaselineLog
	b.on("/x/polymer/web-dynamic/v1/feed/all/update", func(w http.ResponseWriter, r *http.Request) {
		log.add(r.URL.Query().Get("update_baseline"))
		uiExploreJSON(w, 0, map[string]any{"update_num": 2})
	})
	b.on("/x/polymer/web-dynamic/v1/feed/all", func(w http.ResponseWriter, r *http.Request) {
		uiExploreJSON(w, 0, map[string]any{
			"items": []any{}, "offset": "", "has_more": false,
			"update_baseline": seenDynID,
		})
	})
	s, tt, a := newSpaceShell(t, b, true, "77", withSettings(app.Settings{}))
	clock := fakeClockOn(s, fakeClockStart)

	waitFrames(t, tt, "那个点出来了", func() bool { return tt.HasText("2 条新动态") })

	if err := tt.Click("关注动态"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("2 条新动态") {
		t.Errorf("看完动态那个点还在，文字有 %q", tt.Texts())
	}
	waitFrames(t, tt, "基准记上了", func() bool { return a.DynamicBaseline() != "" })
	want := a.DynamicBaseline()
	if want == "" {
		t.Fatalf("点过之后基线还是空的")
	}

	// 下一轮：基线往后挪了，而 B 站说「又有 2 条」→ 那个点要再亮。
	clock.Advance(wantFeedInterval)
	waitFrames(t, tt, "那个点又亮了", func() bool { return tt.HasText("2 条新动态") })

	if !log.has(want) {
		t.Errorf("下一轮问的基线里没有那个新基线 %q（问过的：%v）", want, log.all())
	}
}

// TestTheRedDotCatchesUpWhenThePageIsAlreadyOpen 验「那一页已经开着」的时候，
// 点那个点也会把「看过基准」追上来。
//
// ⚠️ **为什么这一条要单独验**：那一页开着的时候它自己**不会刷新**（它只在第一次
// 进去时拉第一页），于是「看过基准」停在旧的那一条 → B 站一直说「还有新的」→
// **那个点每五分钟回来一次**（票面「点了不该马上又冒出来」）。
//
// 所以点那个点的时候要**现拉一次**动态流的第一页（那个 catchUp），拿它
// update_baseline 里那个 id 当基准。
func TestTheRedDotCatchesUpWhenThePageIsAlreadyOpen(t *testing.T) {
	b := newUIExplore(t)
	var log feedBaselineLog
	var feedMu sync.Mutex
	feedCalls := 0
	b.on("/x/polymer/web-dynamic/v1/feed/all/update", func(w http.ResponseWriter, r *http.Request) {
		log.add(r.URL.Query().Get("update_baseline"))
		uiExploreJSON(w, 0, map[string]any{"update_num": 3})
	})
	// 动态流：第一页给旧的基线，之后（catchUp 那一次）给新的——好看出基准追上来。
	b.on("/x/polymer/web-dynamic/v1/feed/all", func(w http.ResponseWriter, r *http.Request) {
		feedMu.Lock()
		feedCalls++
		id := seenDynID
		if feedCalls > 1 {
			id = seenDynIDNew
		}
		feedMu.Unlock()
		uiExploreJSON(w, 0, map[string]any{
			"items": []any{}, "offset": "", "has_more": false,
			"update_baseline": id,
		})
	})
	s, tt, a := newSpaceShell(t, b, true, "77", withSettings(app.Settings{}))
	fakeClockOn(s, fakeClockStart)

	// 先把那一页打开：它自己拉第一页，于是基准是那一条旧的。
	s.navigate(dynamicFeedPath)
	waitFrames(t, tt, "那一页拉完了", func() bool { return s.dynamicFeedOf().started })
	waitFrames(t, tt, "基准记上了", func() bool { return a.DynamicBaseline() == seenDynID })

	// 点那个点：那一页已经开着（它不会自己刷新），所以靠 catchUp 把基准追上来。
	if err := tt.Click("关注动态"); err != nil {
		t.Fatal(err)
	}
	waitFrames(t, tt, "基准追上来了", func() bool { return a.DynamicBaseline() == seenDynIDNew })
	if got := a.DynamicBaseline(); got != seenDynIDNew {
		t.Errorf("基准是 %q，want %q（那一页开着的时候要现拉一次才能追上）", got, seenDynIDNew)
	}
}

// TestNothingIsAskedWhenNobodyIsLoggedIn 验**没登录时一个请求都不发**。
//
// 动态流是「我关注的人在发什么」，没有登录态就没有这个列表；而 B 站对那个接口
// 回 -101——那个 -101 在别的层和「网络断了」长得一模一样。
func TestNothingIsAskedWhenNobodyIsLoggedIn(t *testing.T) {
	b := newUIExplore(t)
	var log feedBaselineLog
	b.on("/x/polymer/web-dynamic/v1/feed/all/update", func(w http.ResponseWriter, r *http.Request) {
		log.add(r.URL.Query().Get("update_baseline"))
		uiExploreJSON(w, 0, map[string]any{"update_num": 3})
	})
	_, tt, _ := newSpaceShell(t, b, false, "", withSettings(app.Settings{}))

	tt.Frame()
	tt.Frame()
	if got := log.count(); got != 0 {
		t.Errorf("没登录也问了 %d 次", got)
	}
	if tt.HasText("3 条新动态") {
		t.Errorf("没登录却有那个点，文字有 %q", tt.Texts())
	}
}

// TestAnAnswerThatComesBackAfterReadingIsIgnored 验「在途的那一趟」不会把点点亮。
//
// 场景：问出去了，答案还在路上，用户这时候点进动态页把点清掉了；然后答案回来
// （它说的是「用户还没看的时候」的数）——它要是被当真，点就又亮了，而用户明明
// 已经看过了。
func TestAnAnswerThatComesBackAfterReadingIsIgnored(t *testing.T) {
	s, tt := newLoggedInShell(t, "42")
	tt.SetFocused(true)
	fakeClockOn(s, fakeClockStart)

	// 假问：它把回调扣住，答案晚点才给。
	var pending func(int, error)
	s.feed.ask = func(done func(int, error)) { pending = done }

	tt.Frame()
	if pending == nil {
		t.Fatal("那一趟没有问出去")
	}

	// 用户点进动态页：点被清掉。
	if err := tt.Click("关注动态"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("3 条新动态") {
		t.Fatalf("点之前那个点就在，文字有 %q", tt.Texts())
	}

	// 答案这时候才回来——它说的是 3 条。
	pending(3, nil)
	tt.Frame()
	tt.Frame()
	if tt.HasText("3 条新动态") {
		t.Errorf("看过的动态又被点亮了，文字有 %q", tt.Texts())
	}
}

// TestTheQueryGoesOutRightAfterTheAppOpens 验「打开 app 就问一次」。
//
// ⚠️ **不是等五分钟**：Biu 那个 `useRequest` 挂上就发第一次
// （`user-feed/index.tsx:14`），我们这一版也是（`tick` 里零值的 `next` 就是
// 「马上」）。用户第一次打开就该看见那个点，而不是干等五分钟。
func TestTheQueryGoesOutRightAfterTheAppOpens(t *testing.T) {
	b := newUIExplore(t)
	var log feedBaselineLog
	b.on("/x/polymer/web-dynamic/v1/feed/all/update", func(w http.ResponseWriter, r *http.Request) {
		log.add(r.URL.Query().Get("update_baseline"))
		uiExploreJSON(w, 0, map[string]any{"update_num": 0})
	})
	_, tt, _ := newSpaceShell(t, b, true, "77", withSettings(app.Settings{}))

	waitFrames(t, tt, "第一趟问出去了", func() bool { return log.count() >= 1 })
	if got := log.at(0); got != "0" {
		t.Errorf("第一趟问的基线是 %q，want 0（一次都没看过 → 从头算）", got)
	}
}
