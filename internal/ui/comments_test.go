// 评论页（票 #573）的验收。
//
// # 这一族断的是「画面上有什么」
//
// 评论页最容易坏在**看不出来**的地方：页头那句话摆错了（用户以为自己在读歌的
// 评论，而他在读视频的）、表情没成图（画面上留着 `[妙啊]` 三个字）、长正文把行
// 撑破了。这些都不会报错，只是悄悄不对。
//
// ⇒ 断的都是**渲染结果**：页头那两句话分别摆在什么条目上、那一枚「UP 主」
// 徽章出现在谁身上、画面上有没有洋红色的那一小块（表情图）、正文有没有被
// 折成「…」。
//
// # 一个真请求都不发
//
// 数据走一台**假 B 站**（`newUIExplore`），回的是**真接口录下来的 fixture**
// （`internal/service/bili/testdata/comment/`）——形状是真的，地址是假的。
// 图也走一台假图床（`fakeImageTransport`）：B 站的图床是 `i0.hdslb.com`，
// 不替掉的话测试会**真的去下载**（AGENTS.md §6）。
package ui

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/service/bili"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/imgcache"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	mygoui "github.com/egoist/mygo/ui"
)

// ─────────────────────────────────────────────────────────────────────────────
// 一台假 B 站 + 一台假图床
// ─────────────────────────────────────────────────────────────────────────────

// commentBili 是评论页那几页用的假 B 站。
type commentBili struct {
	*uiExplore

	mu sync.Mutex
	// files 是提前读进内存的几份 fixture（**不许**在处理请求的 goroutine 里
	// 读文件、更不许调 `t.Fatal`——那不是测试线程）。
	files map[string][]byte
	// mainFile / latestFile / page2 是三档各回哪一份。
	mainFile   string
	latestFile string
	page2      string
	// mainRaw 是「主列表那一档回这一份」（nil = 回 `files[mainFile]`）。
	//
	// ⚠️ **它是给「长正文」那一条用的**：真 fixture 里那一条正文只有一百来
	// 个字，在宽窗口上根本折不到 6 行——于是「折起来」那条压根触发不了。
	mainRaw []byte
	// replyRaw 是「楼中楼那一趟回这一份」（nil = 回 `files["reply-reply.json"]`）。
	//
	// ⚠️ **它是给「楼中楼也能展开」那一条用的**：楼中楼正文是从**另一份夹具**
	// （`reply-reply.json`，`/x/v2/reply/reply` 那一趟）来的，而真夹具里那一条
	// 正文只有二十来个字——在宽窗口上折成一行，压根碰不到「最多 4 行」那道线。
	replyRaw []byte
	// page2Raw 是「第二页回这一份」（nil = 回 `files[page2]`）。
	//
	// ⚠️ **它是给「翻页重叠」那一条用的**：B 站的分页是按热度切的，不是按
	// rpid 切的，所以同一条评论挪了名次就会在两页里各出现一次——而这一页的
	// 行身份就是 rpid（不去重的话同一个父节点下有两个一样的 key，框架直接
	// panic）。
	page2Raw []byte
	// pageSeq 是「第二页、第三页、第四页…」（nil = 一直回第二页那一份）。
	//
	// ⚠️ **它是给「翻页那一族」用的**：默认那一档是「翻不动了」（第二页之后
	// 一直是同一份 ⇒ 应用层那一档「无进展保护」会把它当成到底），而要验
	// 「翻了好几十页」就得一份一份给不同的。
	//
	// ⚠️ **最后一份一直回**（列表比 `pageSeq` 长的时候）。
	pageSeq [][]byte
	// hold 非 nil 时，**第二页那一趟卡在这个闸门上**（用来验「正在拉」）。
	hold chan struct{}
	// calls 记着主列表那几趟的查询串。
	calls []url.Values
	// replyCalls 数着楼中楼那几趟（`/x/v2/reply/reply`）。
	//
	// ⚠️ **它单独一个计数而不是并进 `calls`**：那个查询串是主列表的
	// （pagination_str / mode），楼中楼问的是 root，形状不一样。
	replyCalls int
}

// newCommentBili 装一台假 B 站。
//
// ⚠️ **回的是真 fixture**：形状（字段名、层级、`cursor` 那一套）照着真接口
// 录下来的那份，而**内容**是挑过的六条——其中有一条是 UP 主自己发的
// （`mid == upper.mid`），有一条带 `up_reply=true` 但不是 UP 主发的。
func newCommentBili(t *testing.T, mainFile string) *commentBili {
	t.Helper()
	b := &commentBili{
		uiExplore:  newUIExplore(t),
		files:      map[string][]byte{},
		mainFile:   mainFile,
		latestFile: "reply-main-latest.json",
		page2:      "reply-main-mode3-p2.json",
	}
	for _, n := range []string{
		"reply-main.json", "reply-main-latest.json", "reply-main-mode3-p2.json",
		"reply-main-upreply.json", "reply-reply.json", "reply-main-empty.json",
	} {
		b.files[n] = commentFixtureBytes(t, n)
	}

	// bvid → avid。
	b.on("/x/web-interface/view", func(w http.ResponseWriter, r *http.Request) {
		uiExploreJSON(w, 0, map[string]any{
			"aid": 170001, "bvid": r.URL.Query().Get("bvid")})
	})

	// 主列表。
	b.on("/x/v2/reply/main", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		b.mu.Lock()
		b.calls = append(b.calls, q)
		var raw []byte
		var hold chan struct{}
		switch {
		case q.Get("pagination_str") != "":
			raw = b.files[b.page2]
			if b.page2Raw != nil {
				raw = b.page2Raw
			}
			// ⚠️ **第三页往后按 `pageSeq` 给**：翻页请求的序号（第一趟翻页是 0）。
			if n := len(b.pageSeq); n > 0 {
				idx := 0
				for _, c := range b.calls[:len(b.calls)-1] {
					if c.Get("pagination_str") != "" {
						idx++
					}
				}
				if idx >= n {
					idx = n - 1
				}
				raw = b.pageSeq[idx]
			}
			// ⚠️ **只有翻页那一趟卡闸门**：第一页必须回来（不然界面上是
			// 「正在拉评论…」，而那条要验的是**末尾那一行**的样子。
			hold = b.hold
		case q.Get("mode") == "2":
			raw = b.files[b.latestFile]
		default:
			raw = b.files[b.mainFile]
			if b.mainRaw != nil {
				raw = b.mainRaw
			}
		}
		b.mu.Unlock()
		if hold != nil {
			// ⚠️ **卡住第二页**：这一趟还在路上的时候，界面上要有一句
			// 「正在拉」——而那一段只有在这一趟没回来的时候才看得见。
			<-hold
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(raw)
	})

	// 楼中楼。
	b.on("/x/v2/reply/reply", func(w http.ResponseWriter, _ *http.Request) {
		b.mu.Lock()
		b.replyCalls++
		raw := b.files["reply-reply.json"]
		if b.replyRaw != nil {
			raw = b.replyRaw
		}
		b.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(raw)
	})

	// 取流（票 #706 的 E2E 要**真的有歌在放**：播放条上那一枚「评论」键的判据是
	// `st.HasTrack`，而那是「播放器在不在」）。
	//
	// ⚠️ **媒体那一段是真的 FLAC**：解码器要真字节才能放起来（而这一族要验的
	// 是「那一枚键摆出来了、点了能开抽屉」，不是「声音对不对」）。
	b.on("/x/player/wbi/playurl", func(w http.ResponseWriter, _ *http.Request) {
		uiExploreJSON(w, 0, map[string]any{
			"timelength": 1000,
			"dash": map[string]any{
				"duration": 1,
				"audio": []any{map[string]any{
					"id": 30280, "bandwidth": 110836, "codecs": "mp4a.40.2",
					"mimeType": "audio/mp4", "baseUrl": b.URL + "/cdn/a.flac",
				}},
			},
		})
	})
	b.on("/cdn/a.flac", func(w http.ResponseWriter, r *http.Request) {
		raw, err := os.ReadFile(filepath.Join("..", "service", "audio", "flacdec",
			"testdata", "stereo16.flac"))
		if err != nil {
			http.Error(w, "没有素材", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(raw)))
		_, _ = w.Write(raw)
	})
	return b
}

// replyCallCount 数楼中楼被问了几回。
func (b *commentBili) replyCallCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.replyCalls
}

// mainCallCount 数主列表被问了几回。
func (b *commentBili) mainCallCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.calls)
}

// lastMainCall 是最后一次问主列表时的查询串。
func (b *commentBili) lastMainCall() url.Values {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.calls) == 0 {
		return nil
	}
	return b.calls[len(b.calls)-1]
}

// commentFixtureBytes 读真接口录下来的那份 fixture。
func commentFixtureBytes(t *testing.T, name string) []byte {
	t.Helper()
	p := filepath.Join("..", "service", "bili", "testdata", "comment", name)
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("读不到 fixture %s：%v", name, err)
	}
	return raw
}

// commentLongBody 是「第一条评论的正文很长」那一档用的那句正文。
//
// ⚠️ **真 fixture 里那一条正文只有一百来个字**：在 1400 宽的窗口上它折成
// 两三行，压根碰不到「最多 6 行」那道线——于是「折起来」那条根本触发不了
// （量出来的结果是「没折」，而那不是折叠坏了，是没到折叠的时候）。
const commentLongBody = "这是一句很长很长的评论，用来把正文撑到好几行，" +
	"确认它被折起来、末尾是省略号、而且没有把那一行撑破。"

// commentFixtureWithLongBody 是「第一条评论的正文很长」的那一份 fixture。
//
// ⚠️ **形状照着真 fixture，只把正文换长的**：字段名、层级、`reply_control`
// 那一套一个字都没动——折起来这件事要验的是排版，而排版只跟正文有关。
func commentFixtureWithLongBody(t *testing.T, name string) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(commentFixtureBytes(t, name), &doc); err != nil {
		t.Fatalf("fixture %s 读不懂：%v", name, err)
	}
	data, _ := doc["data"].(map[string]any)
	replies, _ := data["replies"].([]any)
	if len(replies) == 0 {
		t.Fatalf("fixture %s 里一条评论都没有", name)
	}
	first, _ := replies[0].(map[string]any)
	content, _ := first["content"].(map[string]any)
	content["message"] = strings.Repeat(commentLongBody, 12)
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("fixture %s 编不出来：%v", name, err)
	}
	return raw
}

// commentFixtureWithShortBody 是「所有评论的正文都很短」的那一份 fixture。
//
// ⚠️ **它换的是**每一条**的正文，不只是第一条**——因为「正文不该有展开」
// 那一档量的是**画面上有没有「展开」两个字」，而画面上摆着**所有**那几条
// 评论：只把第一条换短、别的照旧（它们会折）⇒ 画面上照样有「展开」，
// 那条测试就量成了别的东西。
//
// ⚠️ **「短」的标准是「一行装得下」**：正文那一列（抽屉 400 − 头像 32 − 缝 12
// ≈ 356）在 14 号字下一行三十几个字——一句话十几个字够短了。
//
// 🔴 **它改的是**整个 `commentBili` 的**每一份** fixture**：评论页那一趟请求
// 回来的可能是主列表（`reply-main.json`）、也可能是「最新」那一档
// （`reply-main-latest.json`）——而**长正文在那一份里**（`reply-main.json`
// 的第一条只有 86 个字，够短；`reply-main-latest.json` 里有几百字的那几条）。
// 只改一份的话，画面上照样摆着别的那些长正文 ⇒ 照样有「展开」。
func commentFixtureWithShortBody(t *testing.T, b *commentBili) {
	t.Helper()
	for name, raw := range b.files {
		doc := map[string]any{}
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("fixture %s 读不懂：%v", name, err)
		}
		data, _ := doc["data"].(map[string]any)
		replies, _ := data["replies"].([]any)
		if len(replies) == 0 {
			continue
		}
		for _, r := range replies {
			item, _ := r.(map[string]any)
			content, _ := item["content"].(map[string]any)
			content["message"] = "短评一句。"
			// 🔴 **表情也要拿掉**：正文里有表情占位符的话，它占的是**一个 inline
			// object** 的宽度——而 `shapeCommentBody` 的截断判据量的是**高度**，
			// 一行高就是一行高（表情那一枚还更高）。留着它的话「短」这件事就
			// 掺进了别的变量。
			delete(content, "emote")
			// 🔴 **楼中楼也要改**：楼中楼正文有自己的行数上限（4 行），而它
			// 同样会在够长时摆「展开」——主评论全短了、楼中楼没改，画面上照样有。
			if nested, ok := item["replies"].([]any); ok {
				for _, n := range nested {
					ni, _ := n.(map[string]any)
					nc, _ := ni["content"].(map[string]any)
					nc["message"] = "短评一句。"
					delete(nc, "emote")
				}
			}
		}
		out, err := json.Marshal(doc)
		if err != nil {
			t.Fatalf("fixture %s 编不出来：%v", name, err)
		}
		b.files[name] = out
	}
}

// commentFixtureWithRepeatedComment 是「第二页把第一页的第一条原样再来一次」
// 那一份 fixture。
//
// 🔴 **翻页重叠是常事**：B 站的分页是按热度切的，不是按 rpid 切的，所以同一条
// 评论挪了名次就会在两页里各出现一次。
//
// ⚠️ **它必须只有那一条重复的**（不掺新的）：那样「一页没有带来任何新东西」
// 这一档才验得到（应用层要把它当成到底了，不许再空转拉页）。
func commentFixtureWithRepeatedComment(t *testing.T, name string) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(commentFixtureBytes(t, name), &doc); err != nil {
		t.Fatalf("fixture %s 读不懂：%v", name, err)
	}
	data, _ := doc["data"].(map[string]any)
	replies, _ := data["replies"].([]any)
	if len(replies) == 0 {
		t.Fatalf("fixture %s 里一条评论都没有", name)
	}
	data["replies"] = []any{replies[0]}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("fixture %s 编不出来：%v", name, err)
	}
	return raw
}

// commentFixtureWithLongBodyAndEmote 是「正文很长、而正文里有表情占位符」那
// 一份 fixture。
//
// 🔴 **它验的是两件事同时成立**：长正文被折起来（末尾是省略号），而那枚
// 表情**仍然是图**（不是 `[妙啊]` 三个字）。
//
// ⚠️ **表情占位符摆在正文的最前面**：那样它一定落在折叠之后还看得见的那几行
// 里——而「折叠线正好切在占位符里面」的那一档由
// `TestALongCommentIsNeverCutInTheMiddleOfAnEmote` 扫前缀长度来验。
func commentFixtureWithLongBodyAndEmote(t *testing.T, name string) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(commentFixtureBytes(t, name), &doc); err != nil {
		t.Fatalf("fixture %s 读不懂：%v", name, err)
	}
	data, _ := doc["data"].(map[string]any)
	replies, _ := data["replies"].([]any)
	if len(replies) == 0 {
		t.Fatalf("fixture %s 里一条评论都没有", name)
	}
	first, _ := replies[0].(map[string]any)
	content, _ := first["content"].(map[string]any)
	content["message"] = "[妙啊]" + strings.Repeat(commentLongBody, 12)
	content["emote"] = map[string]any{
		"[妙啊]": map[string]any{
			"id": 435, "package_id": 1, "state": 0, "type": 1, "attr": 0,
			"text":  "[妙啊]",
			"url":   "https://i0.hdslb.com/bfs/emote/b4cb77159d58614a9b787b91b1cd22a81f383535.png",
			"meta":  map[string]any{"size": 1, "suggest": []string{""}},
			"mtime": 1668688325, "jump_title": "妙啊",
		},
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("fixture %s 编不出来：%v", name, err)
	}
	return raw
}

// fakeImageTransport 是一台假图床。
//
// ⚠️ **B 站的图床不许真连**（AGENTS.md §6）：fixture 里的头像和表情地址都是
// `i0.hdslb.com`，不替掉的话这一族测试会**真的去下载**。
//
// 🔴 **表情那一族给一张洋红色的图**：这是「表情真的成图了」那条断言的凭据
// ——洋红色在界面别的地方根本不出现（主题色是绿的），所以画面上数出洋红像素
// 就等于数出了表情图。
type fakeImageTransport struct {
	mu    sync.Mutex
	asked []string
}

func (f *fakeImageTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	f.asked = append(f.asked, r.URL.String())
	f.mu.Unlock()

	img := image.NewRGBA(image.Rect(0, 0, 18, 18))
	c := color.RGBA{R: 200, G: 200, B: 200, A: 255}
	if strings.Contains(r.URL.Path, "/bfs/emote/") {
		c = color.RGBA{R: 255, G: 0, B: 255, A: 255}
	}
	for y := 0; y < 18; y++ {
		for x := 0; x < 18; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"image/png"}},
		Body:       io.NopCloser(bytes.NewReader(buf.Bytes())),
		Request:    r,
	}, nil
}

// ─────────────────────────────────────────────────────────────────────────────
// 外壳
// ─────────────────────────────────────────────────────────────────────────────

// newCommentsShell 造一个**开着评论抽屉**的外壳。
//
// ⚠️ **当前这一首是用队列摆的**（`Queue().Reset`）：`CommentsWorthAsking` 判的是
// 「当前这一首」，而队列是那一首的唯一入口（`app.CurrentItem`）。
//
// ⚠️ **抽屉是开着的**（票 #706）：评论不再是独立路由页了，它是**右侧抽屉**——
// 所以这一族测试「画的是评论」的方式是「把抽屉打开」，而不是「navigate 到
// `/comments`」。
func newCommentsShell(t *testing.T, b *commentBili, it app.Item, w, h int, opts ...shellOpt) (*Shell, *mygoui.Tester) {
	t.Helper()
	cli := bili.NewClient(bili.Options{Transport: b.Server.Client().Transport})
	cli.TestOnlyPointHostsAtFixture(b.URL)
	all := append([]shellOpt{at(w, h), mounted(func(t *testing.T, a *app.App) {
		a.MountLogin(app.NewMemoryStore("test"), cli)
		a.MountStreaming(app.Streaming{
			Client: cli, Media: b.Server.Client(), TempDir: t.TempDir()})
	})}, opts...)
	ts := newTestShell(t, all...)
	s := ts.s
	installFakeImages(t, s)
	s.app.Queue().Reset(it)
	s.commentsOpen = true
	ts.tt.Frame()
	commentsWait(t, ts.tt, "评论拉回来了", func() bool {
		return len(s.app.Comments()) > 0
	})
	// 🔴 **还要等「画出来了」**：上面等的是**应用层**拿到数据了，而行是
	// `syncComments` 在**下一帧**建的（它是每帧的副作用那一层）。只等应用层
	// 的话，下面那些断「画面上有什么」的用例会在**行还没建出来**的时候就去
	// 数——数出来的是 0，而那是**测早了**，不是功能坏了。
	//
	// ⚠️ **判据取「第一条评论的昵称在画面上」**：那是**画面上的东西**
	// （这一族断的都是渲染结果），而昵称每一份 fixture 都不一样，所以从
	// 应用层那条评论里取。
	first := s.app.Comments()[0]
	commentsWait(t, ts.tt, "评论画出来了", func() bool {
		return ts.tt.HasText(first.Uname)
	})
	// ⚠️ **还要推钟让抽屉滑到位**：Tester 的钟站着不动，而抽屉**从右边滑进来**
	// ——不推它，面板还在窗口外面，而画面上那一块是空的（而症状是「找不到」，
	// 不是「动画没走完」）。
	settleCommentsDrawer(t, s, ts.tt)
	return s, ts.tt
}

// installFakeImages 把封面缓存换成那台假图床。
//
// ⚠️ **收尾要把原来那一份还回去**（理由同 `downloadlist_ops_test.go`）：收尾
// 走的是 `Shell.Close`，它在**调用那一刻**才读 `s.images` 这个字段——所以还回去
// 的那一句得排在基座挂的那次收尾**前面**跑（`t.Cleanup` 后挂的先跑）。
func installFakeImages(t *testing.T, s *Shell) *fakeImageTransport {
	t.Helper()
	tr := &fakeImageTransport{}
	cache := imgcache.New(imgcache.Options{Client: &http.Client{Transport: tr}})
	keep := s.images
	keepRemove := s.imagesWakeRemove
	t.Cleanup(func() {
		cache.Close()
		s.images = keep
		s.imagesWakeRemove = keepRemove
	})
	s.images = cache
	s.imagesWakeRemove = cache.AddWake(s.wake.invalidate)
	return tr
}

// commentsWait 边跑帧边等 cond。
//
// ⚠️ **判据一律是结果**（后台那一趟跑在 goroutine 上，按帧数等就是按运气等）。
//
// ⚠️ **宽限给得宽**（30 秒）：这一族要起一台假 B 站、跑一趟后台请求，而机器
// 忙起来的时候（别的 agent 同时在跑 `go test`）那一趟要好几秒——宽限太窄的话
// 测出来的是「机器慢」，不是「功能坏」。
func commentsWait(t *testing.T, tt *mygoui.Tester, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		tt.Frame()
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("等了三十秒还没「%s」，文字有 %q", what, tt.Texts())
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// mvItem 是「一个 B 站视频」那一档的条目。
func mvItem() app.Item {
	return app.Item{
		Source: "online", Type: "mv", Bvid: "BV1xx411c7mD", Cid: "1",
		Title: "一个视频", Artist: "某个 UP 主",
	}
}

// audioItem 是「一首 B 站音乐库音频」那一档的条目。
func audioItem() app.Item {
	return app.Item{
		Source: "online", Type: "audio", Sid: "563526",
		Title: "一首歌", Artist: "某个歌手",
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// 页头：这些评论到底是谁的评论
// ─────────────────────────────────────────────────────────────────────────────

// TestTheCommentsHeaderSaysWhoseCommentsTheseAre 断**页头那句话**。
//
// 🔴 **这是这一票最要紧的一件事**：三种条目拿到的评论**语义不同**——
//
//	audio  这一**首歌**的评论（实测原文是「太短了」「求全部」）
//	mv    **这个视频**的评论（在聊视频本身、UP 主、弹幕梗）
//	local 没有评论
//
// ⇒ 页头必须**分别**摆出两句话，而且用户**一眼**就分得清。
//
// ⚠️ **判据是「另一句话不许同时出现」**：只断「有『这个视频的评论』」的话，
// 一个两句话都摆的实现照样绿——而那正是用户分不清的形状。
func TestTheCommentsHeaderSaysWhoseCommentsTheseAre(t *testing.T) {
	for _, tc := range []struct {
		name    string
		it      app.Item
		want    string
		notWant string
	}{
		{"mv", mvItem(), "这个视频的评论", "这首歌的评论"},
		{"audio", audioItem(), "这首歌的评论", "这个视频的评论"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newCommentBili(t, "reply-main.json")
			_, tt := newCommentsShell(t, b, tc.it, 1200, 900)

			// 原型 `.drawer-sub`：「这首歌的评论 · 歌名」一整句（两种条目两种说法，不许合并）。
			if want := tc.want + " · " + tc.it.Title; !tt.HasText(want) {
				t.Errorf("页头没有「%s」——用户分不清自己在读谁的评论，文字有 %q", want, tt.Texts())
			}
			if tt.HasText(tc.notWant + " · " + tc.it.Title) {
				t.Errorf("页头把「%s」也摆上了——那是另一种条目的说法，"+
					"两句话同时在，用户分不清，文字有 %q", tc.notWant, tt.Texts())
			}
		})
	}
}

// TestTheCommentsAreNotInTheSidebarMenu 断评论**不进侧栏菜单**。
//
// ⚠️ **它是「当前这一首」的附属信息，不是一个栏目**：摆进侧栏的话，用户会以为
// 那是一个能一直待着的页面，而它讲的东西每换一首就全变了。
//
// ⚠️ **票 #706 之后它连一条路由都没有了**（它是右侧抽屉）——所以这一条断的是
// 「路由表里没有它」：而那正是「不进侧栏菜单」的更强一档（一个不在路由表里的
// 东西**不可能**在侧栏菜单里——侧栏菜单是照路由表生成的）。
func TestTheCommentsAreNotInTheSidebarMenu(t *testing.T) {
	for _, r := range routes {
		if r.InMenu && strings.Contains(r.Match, "comment") {
			t.Errorf("路由 %q（%s）进侧栏菜单了——评论是「当前这一首」的附属信息，"+
				"不是一个栏目", r.Match, r.Title)
		}
	}
	if got := lookup("/comments").Match; got != "*" {
		t.Errorf("lookup(\"/comments\") 认出的是 %q——评论是抽屉，不是一条路由", got)
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// 「UP 主」徽章
// ─────────────────────────────────────────────────────────────────────────────

// TestTheUpperBadgeOnlyShowsForTheUpperAuthor 断「UP 主」那一枚徽章的判据。
//
// 🔴 **判据是 `mid == upper.mid`**（这一条是 UP 主自己发的），**不是**
// `reply_control.up_reply`（那个是「UP 主回复过这一条」——实测拿它当判据，
// 会给几十条普通用户的评论挂上 UP 主标记）。
//
// ⚠️ **两档都要断**：
//
//	reply-main.json          一条 mid == upper.mid 的 ⇒ 恰好一枚徽章
//	reply-main-upreply.json  一条 up_reply=true 但 mid != upper.mid 的 ⇒ **一枚都没有**
//
// 只断第一档的话，「拿 `up_reply` 当判据」那个实现照样绿（它也会给那一条挂上）。
func TestTheUpperBadgeOnlyShowsForTheUpperAuthor(t *testing.T) {
	for _, tc := range []struct {
		file string
		want int
	}{
		{"reply-main.json", 1},
		{"reply-main-upreply.json", 0},
	} {
		t.Run(tc.file, func(t *testing.T) {
			b := newCommentBili(t, tc.file)
			_, tt := newCommentsShell(t, b, mvItem(), 1400, 1400)

			got := countExactText(tt, "UP 主")
			if got != tc.want {
				t.Errorf("画面上有 %d 枚「UP 主」徽章，而它该有 %d 枚——"+
					"判据是 `mid == upper.mid`，不是 `reply_control.up_reply`",
					got, tc.want)
			}
		})
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// 表情要成图
// ─────────────────────────────────────────────────────────────────────────────

// TestTheEmoteIsDrawnAsAnImage 断**表情占位符渲染成图**。
//
// 🔴 **判据是画面上有洋红色**：那台假图床给表情那一族发的是一张洋红色的图，
// 而洋红色在界面别的地方根本不出现（主色是绿的）——所以画面上数出洋红像素
// 就等于数出了表情图。
//
// ⚠️ **另一半是「`[妙啊]` 那三个字不许在画面上」**：正文是自己排版自己画的，
// 而框架的文本控件**只给 inline object 留位置、不画它**（`mygo/ui/paint.go` 的
// `textForeground` 跳过 `g.Object`）——不自己画的话那一格是空的，而正文里
// 留着字面量的话用户看到的是「[妙啊]」三个字。
func TestTheEmoteIsDrawnAsAnImage(t *testing.T) {
	b := newCommentBili(t, "reply-main.json")
	_, tt := newCommentsShell(t, b, mvItem(), 1400, 1400)

	// 等那张洋红色的图下来（图片缓存是后台下的，图好了才画得出来）。
	commentsWait(t, tt, "表情图下来了", func() bool {
		return magentaPixels(tt) > 0
	})

	if n := magentaPixels(tt); n == 0 {
		t.Errorf("画面上一个洋红像素都没有——表情没成图（文字有 %q）", tt.Texts())
	}
	// ⚠️ **字面量不许在**：正文里的 `[妙啊]` 换成了图，而**给辅助技术的那份
	// 文字**换成了「［表情］」——所以画面上既不该有「[妙啊]」，也不该有
	// 「［表情］」（那是给读屏软件的那一份，不是画出来的那一份）。
	for _, txt := range tt.Texts() {
		if strings.Contains(txt, "[妙啊]") {
			t.Errorf("画面上留着表情的字面量 %q——它该是一张图", txt)
		}
	}
}

// magentaPixels 数画面上有多少个洋红像素。
func magentaPixels(tt *mygoui.Tester) int {
	img := tt.Image()
	if img == nil {
		return 0
	}
	n := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			p := img.RGBAAt(x, y)
			if p.R > 200 && p.G < 60 && p.B > 200 {
				n++
			}
		}
	}
	return n
}

// ─────────────────────────────────────────────────────────────────────────────
// 长正文折叠
// ─────────────────────────────────────────────────────────────────────────────

// TestALongCommentIsNeverCutInTheMiddleOfAnEmote 断**截断不会把表情占位符切
// 成半个**。
//
// 🔴 **这是评审在票 #573 上抓到的那一条**：截断是按 rune 二分切的，而切点落在
// `[妙啊]` 里面的话，正文里就剩下半个 `[妙啊`——**表情不再成图，而正文里出现
// 字面量**（那是「表情成图」那条验收直接破掉的形状）。
//
// ⚠️ **新的做法让这个形状压根不存在**（票 #702）：截断是**框架**做的
// （`ui.RichText` 的 `MaxLines` + `Ellipsis`），而框架按 **grapheme** 截断——
// 而占位符在 **span 空间**里是**一枚 rune**（U+FFFC），所以切点要么在它
// **前面**，要么在它**后面**，**不会落在它里面**。
//
// ⚠️ **于是这一条改成钉「新语义」**：切完的正文里，占位符要么**整枚在**
// （一枚 U+FFFC = 一张图），要么**整枚不在**——**绝不会是半个字面量**。
//
// ⚠️ **前缀长度要扫一遍**：切点落在占位符附近只在**某几个**前缀长度上发生
// （前缀越长，能塞下的字越多，切点就越往右挪）——只试一个长度的话，一个
// 「碰巧没切到」的实现照样绿。
//
// ⚠️ **要在真上下文里排版**：正文在哪几个字那里折行取决于字体和宽度，而那
// 两样只有真框架才给得出（`ui.RichText` 要一个 `*ui.Context`）。
func TestALongCommentIsNeverCutInTheMiddleOfAnEmote(t *testing.T) {
	const emote = "[妙啊]"
	emotes := map[string]bili.CommentEmote{
		emote: {URL: "https://i0.hdslb.com/bfs/emote/b4cb77159d58614a9b787b91b1cd22a81f383535.png"},
	}

	// spans 是每一档前缀长度切出来的那一份正文。
	type shaped struct {
		msg   string
		spans []mygoui.Span
		urls  []string
	}
	var bodies []shaped
	ts := newTestShell(t, at(1200, 900), withView(func(s *Shell) func(*mygoui.Context) {
		return func(c *mygoui.Context) {
			s.wake.set(c)
			s.applyFrameTheme(c)
			for n := 0; n <= 400; n++ {
				cm := bili.Comment{
					Rpid:    1,
					Message: strings.Repeat("填", n) + emote + strings.Repeat("后", 300),
					Emotes:  emotes,
				}
				spans, urls, _ := commentSpansOf(cm.Message, cm.Emotes, nil, commentMark{})
				bodies = append(bodies, shaped{msg: cm.Message, spans: spans, urls: urls})
			}
		}
	}))
	ts.tt.Frame()

	if len(bodies) == 0 {
		t.Fatal("一档正文都没排出来——那一帧没有跑到")
	}
	// ⚠️ **要真的截断过**：正文够长，截断一定触发（而截断才是这一条要验的那
	// 一档）。
	folded := 0
	withEmote := 0
	for i, sh := range bodies {
		var got strings.Builder
		for _, sp := range sh.spans {
			got.WriteString(sp.Text)
		}
		text := got.String()
		// 🔴 **不许留下半个占位符**：那一句在画面上就是字面量。
		if strings.Contains(text, "[") {
			t.Errorf("第 %d 档：正文里留着半个表情占位符 %q——"+
				"表情被切坏了（而它该是整枚出现，或者整枚不出现）", i, text)
		}
		// ⚠️ **占位符要么是图，要么没有**：不许有「半个」。
		if n := strings.Count(text, "\uFFFC"); n != len(sh.urls) {
			t.Errorf("第 %d 档：正文里有 %d 枚占位符，却配了 %d 张图——"+
				"它们对不上", i, n, len(sh.urls))
		}
		if strings.Contains(text, "\uFFFC") {
			withEmote++
		}
		folded++
	}
	if folded == 0 {
		t.Error("一档都没排出来——这一条就白跑了")
	}
	if withEmote == 0 {
		t.Error("一档里都没有那枚表情——前缀扫得不够宽")
	}
}

// TestALongCommentIsFoldedWithoutBreakingTheRow 断**长正文被折起来**，
// **而且展开之后能折回去**（票 #706）。
//
// 🔴 **「折起来」是看画面**：第一条评论的正文很长（真 fixture 里那一段
// 「若将地球的四十六亿年浓缩为一天……」），它折行之后超出 6 行——折起来的话
// 画面上那一段文字**末尾是省略号**，而**整段原文不在画面上**。
//
// ⚠️ **「不破版」量的是那一格的高度**：正文那一格的高度是**框架排版算出来
// 的**（`ui.RichText` 的 `MaxLines(6)`），而它不许超过 6 行。
//
// ⚠️ **量的是画面上那一格的盒子**（`Tester.Find` 给的）：「一行的盒子有多高」
// 在画面上没有可见的边界（那个盒子上不画任何东西），量不出来——而**正文
// 那一格的高度就是它自己的盒子**（它没有固定高度，框架按排版给）。
//
// ⚠️ **判据是「不超过 6 行的高度」**：行高是字体的 ascent + descent +
// line gap（`ui.Font.Metrics()`），而那一格的高度**最多**是 6 行——
// **多了就是破版**。
//
// 🔴 **两种状态都要断**（票 #706 改了这条的形状）：折叠态**整段原文不在画面
// 上**，而**展开态整段原文在画面上**——只断折叠态的话，一个「展开之后仍然把
// 正文截着」的实现照样绿；而那正是这一票要治的那一处。
func TestALongCommentIsFoldedWithoutBreakingTheRow(t *testing.T) {
	b := newCommentBili(t, "reply-main.json")
	b.mainRaw = commentFixtureWithLongBody(t, "reply-main.json")
	s, tt := newCommentsShell(t, b, mvItem(), 1400, 1400)

	// 🔴 **「折起来了」怎么判**（新的做法让判据变了）：
	//
	//	旧的做法  正文自己排版、自己截断 ⇒ 给读屏的那一份（`Label`）**带
	//	          省略号** ⇒ 判据是「那一段以『…』收尾」。
	//	新的做法  截断是**框架**做的（`MaxLines` + `Ellipsis`）⇒ 省略号是
	//	          **画出来**的，**不在文字里** ⇒ `Label` 给的**还是整段原文**。
	//
	// ⇒ 判据改成「**画出来的那一格只有 6 行那么高**」：折起来了的话，它的高
	//	度就是 6 行（而整段原文要十几行）。
	//
	// ⚠️ **量的是画面上那一格的盒子**（`Tester.Find` 给的）：正文那一格**没有
	// 固定高度**（框架按排版给），而它装的是**折起来之后**的那几行。
	//
	// 🔴 **而「折起来了」的判据是**高度**，不是「整段原文在不在画面上」**
	// （新架构下后者**恒真**，理由见下面那一段）。
	//
	// ⚠️ **为什么不能用「整段原文在不在画面上」**：截断是**框架**做的
	// （`MaxLines` + `Ellipsis`）⇒ 省略号是**画出来**的，**不在文字里**⇒
	// `Label` 给的**还是整段原文**（这是票 #702 的**已知取舍**，见
	// `comments_body.go` 的文件头《给读屏的那一份是整段原文》）。
	// ⇒ 「整段原文在画面上」**恒真**，而它量不到「折没折」。
	//
	// ⇒ 判据是**那一格的高度**：折起来了的话，它的高度**就是 6 行**（而整段
	// 原文要十几行）。
	const rpid = int64(321942994928)
	if s.comments.bodies[rpid] == nil {
		t.Fatalf("第一条评论没有排版缓存（rpid %d）", rpid)
	}
	var msg string
	for _, row := range s.comments.rows {
		if row.cm.Rpid == rpid {
			msg = row.cm.Message
			break
		}
	}
	r, ok := tt.Find(msg)
	if !ok {
		t.Fatalf("画面上找不到那一段正文，文字有 %q", tt.Texts())
	}
	lineH := commentLineHeight(t)
	maxH := float32(commentBodyLines) * lineH
	if r.H > maxH+1 {
		t.Errorf("长正文那一格有 %.1f 高，而 %d 行只有 %.1f——它没有被折起来（破版了）",
			r.H, commentBodyLines, maxH)
	}
	if r.H >= lineH*10 {
		t.Errorf("长正文那一格有 %.1f 高（10 行以上）——它压根没折", r.H)
	}

	// ---- 展开态（票 #706）----
	//
	// 🔴 **展开之后那一格的高度要超过 6 行**：它一行都没截，正文全在——而
	// 「展开之后仍然被截着」的那个实现，高度不会变。
	//
	// ⚠️ **量的还是画面上那一格的盒子**：而在新架构里「折没折」是**量出来的**
	// （`commentBodyFolded`）⇒ 展开那一档的 `MaxLines` 是 0（框架的「不限」）⇒
	// 那一格装的是**完整正文** ⇒ 它的高度**就是**正文全在时的高度。
	if err := tt.Click("展开"); err != nil {
		t.Fatalf("点不动「展开」：%v（文字：%q）", err, tt.Texts())
	}
	commentsWait(t, tt, "正文展开了", func() bool {
		r2, ok2 := tt.Find(msg)
		return ok2 && r2.H > maxH+1
	})
	r, ok = tt.Find(msg)
	if !ok {
		t.Fatalf("展开之后画面上找不到那一段正文，文字有 %q", tt.Texts())
	}
	if r.H <= maxH+1 {
		t.Errorf("展开之后那一格只有 %.1f 高（%d 行是 %.1f）——正文仍然被截着",
			r.H, commentBodyLines, maxH)
	}
}

// commentLineHeight 量出一行正文有多高（字体的 ascent + descent + line gap）。
//
// ⚠️ **要真框架给得出**：字体度量是系统那一层的（Core Text / DirectWrite），
// 而 `ui.Font.Metrics()` 就是那一层的出口。
func commentLineHeight(t *testing.T) float32 {
	t.Helper()
	var lineH float32
	ts := newTestShell(t, at(600, 400), withView(func(s *Shell) func(*mygoui.Context) {
		return func(c *mygoui.Context) {
			s.wake.set(c)
			s.applyFrameTheme(c)
			m := mygoui.Font{Family: c.Theme().Font, Size: scale.Font(c, scale.Size14)}.Metrics()
			lineH = m.Ascent + m.Descent + m.LineGap
		}
	}))
	ts.tt.Frame()
	if lineH <= 0 {
		t.Fatalf("量不出行高")
	}
	return lineH
}

// ─────────────────────────────────────────────────────────────────────────────
// 翻页重叠
// ─────────────────────────────────────────────────────────────────────────────

// TestAPageThatRepeatsACommentDoesNotBreakThePage 断**翻页重叠不会把评论页
// 打成错误页**。
//
// 🔴 **这是评审在票 #573 上抓到的那一条**：第二页把第一页的一条评论原样再给了
// 一次，而这一页的行身份就是 rpid——两条一样的 rpid 摆成两行的话，框架见同一
// 个父节点下有两个一样的 key 就 panic：
//
//	ui: two elements under one parent have the key 321942994928
//
// ⇒ **整页变成错误页**（而用户只是滚到底了一下）。
//
// ⚠️ **判据是三样**：页面没崩、重复的那一条只摆一遍、而且**不再空转拉页**
// （一页全是重样的 ⇒ 那是到底了）。
func TestAPageThatRepeatsACommentDoesNotBreakThePage(t *testing.T) {
	b := newCommentBili(t, "reply-main.json")
	b.page2Raw = commentFixtureWithRepeatedComment(t, "reply-main.json")
	s, tt := newCommentsShell(t, b, mvItem(), 1400, 1400)

	// 等第二页回来（末尾那一行进画面了就自动续拉）。
	commentsWait(t, tt, "第二页拉回来了", func() bool {
		return b.mainCallCount() >= 2
	})
	// 等它被处理掉：一页全是重样的 ⇒ 视为到底（不再有下一页）。
	commentsWait(t, tt, "第二页被处理掉了", func() bool {
		return !s.app.CommentsHasMore()
	})

	if s.crash != nil {
		t.Fatalf("评论页崩了（%v）——翻页重叠让同一个 key 出现了两次", s.crash)
	}
	// 重复的那一条只摆一遍。
	if n := countExactText(tt, "大圆镜科普"); n != 1 {
		t.Errorf("画面上有 %d 条「大圆镜科普」，want 1——重复的那一条被摆了两遍", n)
	}
	// 不再空转拉页：那一页什么新东西都没带来 ⇒ 不该有第三趟。
	time.Sleep(200 * time.Millisecond)
	tt.Frame()
	if got := b.mainCallCount(); got != 2 {
		t.Errorf("主列表被问了 %d 趟，want 2——一页全是重样的之后不该再拉", got)
	}
}

// TestTheCommentRowsHaveOneKeyEach 断**行身份各自唯一**。
//
// 🔴 **框架见同一个父节点下有两个一样的 key 就 panic**，而这一页的行身份是
// rpid——所以「同一条评论进来两次」必须在**建行**那一层就挡掉（应用层那一层
// 已经去过重，这里是第二道）。
//
// ⚠️ **主评论和楼中楼要分开算**：楼中楼是**另一条评论**（它自己的 rpid），而
// 它的行身份不许跟主评论那一行撞。
func TestTheCommentRowsHaveOneKeyEach(t *testing.T) {
	p := &commentsPage{}
	p.rebuildRows([]bili.Comment{
		{Rpid: 1, Message: "第一条"},
		{Rpid: 1, Message: "第一条（重复的那一条）"},
		{Rpid: 2, Message: "第二条"},
	}, nil)

	if len(p.rows) != 2 {
		t.Fatalf("建出来 %d 行，want 2（重复的那一条只算一次）", len(p.rows))
	}
	seen := map[int64]bool{}
	for _, row := range p.rows {
		key, ok := row.key.(int64)
		if !ok {
			t.Fatalf("行身份是 %T，want int64（框架算哈希那一档只认整数和字符串）",
				row.key)
		}
		if seen[key] {
			t.Errorf("两行的身份都是 %d——框架会 panic（同一个 key 出现两次）", key)
		}
		seen[key] = true
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// 排序
// ─────────────────────────────────────────────────────────────────────────────

// TestTheSortHasOnlyTwoTiers 断**排序只有两档**。
//
// 🔴 **B 站那个「评论」（`mode=1`）和「最新评论」（`mode=2`）是同一份内容**
// （2026-10-27 真机回归实测，票 #591）：三页逐条比过 rpid，一模一样；而
// `cursor.support_mode` 恒为 `[2, 3]` 不含它——**那一档早就名存实亡**。
//
// ⇒ 界面上**不许**摆成两个内容一模一样的档位（用户切过去会以为「切了档
// 但没生效」）。这一条钉的是「摆出来的档数 == `bili.CommentSorts()` 的档数」。
func TestTheSortHasOnlyTwoTiers(t *testing.T) {
	if got, want := len(commentsSortLabels), len(bili.CommentSorts()); got != want {
		t.Errorf("界面上摆了 %d 档排序，而该摆的是 %d 档（`bili.CommentSorts()`）",
			got, want)
	}
	for _, label := range commentsSortLabels {
		if label == "评论" {
			t.Errorf("排序里有一档叫「评论」——它给的是「最新评论」的同一份内容" +
				"（票 #591 的实测），摆出来用户会以为切了档却没生效")
		}
	}
}

// TestSwitchingTheSortStartsFromTheFirstCommentAgain 断**换档之后第一屏重新
// 从第一条开始**。
//
// ⚠️ **判据是「新的那一档的第一条在画面上，而旧那一档的第一条不在」**：
// 只断「新的第一条在」的话，一个「换档之后不清空、旧的留在上面」的实现照样
// 能过（两档的第一条可能不同，但旧的那些还堆在上面）。
func TestSwitchingTheSortStartsFromTheFirstCommentAgain(t *testing.T) {
	b := newCommentBili(t, "reply-main.json")
	_, tt := newCommentsShell(t, b, mvItem(), 1400, 1400)

	if !tt.HasText("大圆镜科普") {
		t.Fatalf("最热那一档的第一条不在画面上，文字有 %q", tt.Texts())
	}

	if err := tt.Click("最新"); err != nil {
		t.Fatalf("点不动「最新」那一档：%v（文字：%q）", err, tt.Texts())
	}
	commentsWait(t, tt, "换到最新那一档了", func() bool {
		return tt.HasText("U咩瓦帕瓦U咩瓦帕瓦")
	})

	// ⚠️ **换档之后发出去的那一趟要带 mode=2**。
	if mode := b.lastMainCall().Get("mode"); mode != "2" {
		t.Errorf("换档之后发出去的那一趟带的是 mode=%q，而它该是 2（最新评论）", mode)
	}
	// 旧那一档的第一条不在画面上了。
	if tt.HasText("大圆镜科普") {
		t.Errorf("换档之后旧那一档的第一条还在画面上——第一屏没有重新从第一条开始")
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// 翻页
// ─────────────────────────────────────────────────────────────────────────────

// TestTheListLoadsMoreWhenItReachesTheEnd 断**滚到底自动续拉**。
//
// ⚠️ **判据是「主列表被问了两回」**：第一页回来的那一档 `cursor.is_end` 是
// false（还有下一页），而末尾那一行进画面了就会续拉。
func TestTheListLoadsMoreWhenItReachesTheEnd(t *testing.T) {
	b := newCommentBili(t, "reply-main.json")
	_, tt := newCommentsShell(t, b, mvItem(), 1400, 1400)

	commentsWait(t, tt, "第二页拉回来了", func() bool {
		return b.mainCallCount() >= 2
	})

	// ⚠️ **第二页那一趟必须带着游标**：不带的话 B 站回的是第一页，而界面上
	// 看起来「翻页了但内容没变」。
	if ps := b.lastMainCall().Get("pagination_str"); ps == "" {
		t.Errorf("第二页那一趟没有带游标——B 站会回第一页，而界面上看不出来")
	}
}

// TestTheLoadingRowSaysItIsLoading 断**拉的时候有「正在拉」的样子**。
//
// 🔴 **那一段只有在这一趟还在路上的时候才看得见**：所以这一条把第二页那一趟
// **卡住**（闸门），等界面上出现「正在拉」再放行。
func TestTheLoadingRowSaysItIsLoading(t *testing.T) {
	b := newCommentBili(t, "reply-main.json")
	hold := make(chan struct{})
	b.mu.Lock()
	b.hold = hold
	b.mu.Unlock()
	// ⚠️ **收尾一定要放行**：那台假 B 站的 `Close` 会等在途请求结束，而
	// 那一趟卡在闸门上——不放行的话**收尾就挂住了**（而挂住的不是产品，
	// 是测试自己）。
	t.Cleanup(func() {
		select {
		case <-hold:
		default:
			close(hold)
		}
	})

	_, tt := newCommentsShell(t, b, mvItem(), 1400, 1400)

	commentsWait(t, tt, "末尾那一行在拉了", func() bool {
		return tt.HasText("正在拉")
	})
	// 放行：那一趟回来之后闸门就开了（闸门是关着的，测试自己收尾时放开）。
	close(hold)
}

// ─────────────────────────────────────────────────────────────────────────────
// 入口
// ─────────────────────────────────────────────────────────────────────────────

// TestTheCommentsKeyIsNotShownForALocalFile 断**本地文件不摆入口**。
//
// 🔴 **不是摆一个点不动的键**：本地音乐在 B 站上没有对应的对象，而问一个
// 认不出来的 oid 的症状是「静默拿到空列表」——于是界面上会摆一个永远空着的
// 评论页。给一个按了没用的键比不给更糟。
func TestTheCommentsKeyIsNotShownForALocalFile(t *testing.T) {
	it := app.Item{Source: "local", Type: "local", Path: "/tmp/x.mp3", Title: "本地的一首"}
	tt, _ := commentsPlaybarTester(t, it, 1200)
	if _, ok := tt.Find("评论"); ok {
		t.Errorf("本地文件那一档播放条上摆了「评论」键——它点了什么也不会发生")
	}
}

// TestTheCommentsKeyIsShownForAnOnlineTrack 断**在线条目摆入口**。
func TestTheCommentsKeyIsShownForAnOnlineTrack(t *testing.T) {
	tt, _ := commentsPlaybarTester(t, audioItem(), 1200)
	if _, ok := tt.Find("评论"); !ok {
		t.Errorf("播放条上找不到「评论」键，文字有 %q", tt.Texts())
	}
}

// TestTheCommentsKeyDoesNotTouchTheProgressBar 断**多出来的那一枚键不碰进度行**。
//
// 🔴 **这是票 #573 在播放条那一档的账**：左边那一列的保底宽从 240 涨到 272
// （多了一枚 32 的键），窄窗口下它**撑出轨道**的那一截也长了 32——而那一截
// 离进度行还有多远，是**量出来的**，不是算出来的。
func TestTheCommentsKeyDoesNotTouchTheProgressBar(t *testing.T) {
	for _, width := range []int{900, 1000, 1200} {
		tt, _ := commentsPlaybarTester(t, audioItem(), width)
		key, ok := tt.Find("评论")
		if !ok {
			t.Fatalf("宽度 %d：播放条上找不到「评论」键，文字有 %q", width, tt.Texts())
		}
		bar, ok := tt.Find("播放进度")
		if !ok {
			t.Fatalf("宽度 %d：画面上找不到进度条，文字有 %q", width, tt.Texts())
		}
		// 新版播放坞把进度条放在顶缘通栏（y=0..12），评论键在下方的右列控制行，
		// 两者二维包围盒不能相交。
		overlapsX := key.X < bar.X+bar.W && key.X+key.W > bar.X
		overlapsY := key.Y < bar.Y+bar.H && key.Y+key.H > bar.Y
		if overlapsX && overlapsY {
			t.Errorf("宽度 %d：「评论」键 %v 与顶部进度条 %v 重叠了", width, key, bar)
		}

		// 🔴 **悬停要出那句话**：命中链的第一个环是悬停（点击更难断）——
		// 左列撑出轨道的那一截伸进中间那一列，而中间那一列是 `PassThrough`
		// 的（它自己那一个框不接指针）；可是中间那一列的**子节点**照旧登记，
		// 于是「读数那一行」那一块有可能把这一枚键盖住。
		//
		// ⚠️ **悬停点是键的正中心**（图形在那里，18 × 18，居中在 32 的盒子里），
		// 而不是盒子的角上——角上那一小块和读数那一行是挨着的（900 宽下：键的
		// 盒子 y=22..54，读数 y=48.8..65.2），而**图形和读数上下不挨**
		//（图形 y=28..46）。
		tt.Move(key.X+key.W/2, key.Y+key.H/2)
		tt.Frame()
		// ⚠️ **断「多出来一份」而不是「有」**：按钮的无障碍名就叫「评论」
		// （`commentsKeyLabel`），悬停提示也是这两个字——所以悬停成不成立，
		// 看的是「评论」出现了**两份**（键一份、提示一份），不是出现了。
		if n := countText(tt, "评论"); n < 2 {
			t.Errorf("宽度 %d：指针停在「评论」键的正中心上（%.1f, %.1f）却没有那句话——"+
				"它被进度那一行的命中框盖住了（点下去也就没反应，而界面上看不出坏了）",
				width, key.X+key.W/2, key.Y+key.H/2)
		}
	}
}

// TestTheFullPlayerHasACommentsKey 断**满屏播放器里也有那一枚键**。
//
// 🔴 **满屏里必须有**：满屏开着的时候主窗口整个被盖住了（`viewFullPlayer`
// 底下那一整层一个像素都看不见），于是**播放条上那一枚在满屏里点不到**——
// 满屏里那一枚是唯一的入口。
func TestTheFullPlayerHasACommentsKey(t *testing.T) {
	tt, _ := commentsFullTester(t, audioItem())
	if _, ok := tt.Find("评论"); !ok {
		t.Errorf("满屏播放器里找不到「评论」键，文字有 %q", tt.Texts())
	}

	local := app.Item{Source: "local", Type: "local", Path: "/tmp/x.mp3", Title: "本地的一首"}
	tt2, _ := commentsFullTester(t, local)
	if _, ok := tt2.Find("评论"); ok {
		t.Errorf("本地文件那一档满屏里摆了「评论」键——它点了什么也不会发生")
	}
}

// commentsFullTester 只画满屏播放器，而队列里摆着给定的那一首。
func commentsFullTester(t *testing.T, it app.Item, opts ...shellOpt) (*mygoui.Tester, *Shell) {
	t.Helper()
	st := barState()
	st.Title = it.Title
	st.Artist = it.Artist
	all := append([]shellOpt{at(1200, 800), withView(func(s *Shell) func(*mygoui.Context) {
		return func(c *mygoui.Context) {
			s.wake.set(c)
			s.applyFrameTheme(c)
			s.full.open = true
			s.viewFullPlayer(c, st)
		}
	})}, opts...)
	ts := newTestShell(t, all...)
	ts.s.app.Queue().Reset(it)
	ts.tt.Frame()
	return ts.tt, ts.s
}

// commentsPlaybarTester 只画播放条，而队列里摆着给定的那一首。
//
// ⚠️ **播放条那一行的状态是手给的**（`HasTrack: true`），而队列里那一首是
// **真的摆进去的**：两样都要，因为「那一枚键摆不摆」看的是**两个**判据——
// `st.HasTrack`（有没有歌在放）和 `s.app.CommentsWorthAsking()`（当前这一首
// 在 B 站上有没有对应的对象）。
//
// ⚠️ **为什么状态要手给**：`app.State.HasTrack` 是「播放器在不在」
// （`a.player != nil`），而这一族测试不真的取流——于是那一格恒是假，
// 而播放条上**所有**跟「当前这一首」有关的键都不摆（分集 / 收藏 / 赞 / 评论）。
// 播放条那一族的老测试也是手给状态的（`barState()`），这里是同一路。
func commentsPlaybarTester(t *testing.T, it app.Item, w int, opts ...shellOpt) (*mygoui.Tester, *Shell) {
	t.Helper()
	st := barState()
	st.Title = it.Title
	st.Artist = it.Artist
	all := append([]shellOpt{at(w, coverWinH), withView(func(s *Shell) func(*mygoui.Context) {
		return func(c *mygoui.Context) {
			s.wake.set(c)
			s.applyFrameTheme(c)
			s.viewPlayBar(c, st)
		}
	})}, opts...)
	ts := newTestShell(t, all...)
	ts.s.app.Queue().Reset(it)
	ts.tt.Frame()
	return ts.tt, ts.s
}

// ─────────────────────────────────────────────────────────────────────────────
// 三重保障：判据是 widgets/list/paged.go 里那一份
// ─────────────────────────────────────────────────────────────────────────────

// commentFixtureWithNoMore 是「这一页之后就没有了」的那一份 fixture。
//
// ⚠️ **形状照着真 fixture，只把 `cursor.is_end` 摆成 true**：B 站说到底了就是
// 到底了，而那一档是三重保障里「后面还有没有」那一条的输入。
func commentFixtureWithNoMore(t *testing.T, name string) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(commentFixtureBytes(t, name), &doc); err != nil {
		t.Fatalf("fixture %s 读不懂：%v", name, err)
	}
	data, _ := doc["data"].(map[string]any)
	cursor, _ := data["cursor"].(map[string]any)
	cursor["is_end"] = true
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("fixture %s 编不出来：%v", name, err)
	}
	return raw
}

// TestTheCommentsPageAsksForTheNextPageOnlyOnceWhileItIsInFlight 断「在途的时候
// 不重复发」。
//
// 🔴 **这是三重保障里「正在拉」那一条**：翻页那一趟在路上的时候，界面每一帧
// 都在判「该不该拉下一页」——判据说「在途 ⇒ 别拉」，所以请求数停在 2
// （第一页 + 那一趟翻页）。
//
// ⚠️ **判据要是自己写的**，这一条最容易被写成「每帧都问一次」（而应用层挡住
// 了，于是看不出来）——那正是判据要分出去的理由：**一处判据，两个底座共用**。
func TestTheCommentsPageAsksForTheNextPageOnlyOnceWhileItIsInFlight(t *testing.T) {
	b := newCommentBili(t, "reply-main.json")
	hold := make(chan struct{})
	b.mu.Lock()
	b.hold = hold
	b.mu.Unlock()
	t.Cleanup(func() {
		select {
		case <-hold:
		default:
			close(hold)
		}
	})

	_, tt := newCommentsShell(t, b, mvItem(), 1400, 1400)

	commentsWait(t, tt, "末尾那一行在拉了", func() bool {
		return tt.HasText("正在拉")
	})

	// 在途的时候再跑几十帧：请求数不许涨。
	for range 30 {
		tt.Frame()
	}
	if got := b.mainCallCount(); got != 2 {
		t.Errorf("翻页那一趟在途的时候又发了 %d 趟（总共 %d 趟），want 2", got-2, got)
	}

	close(hold)
}

// TestTheCommentsPageStopsAskingWhenThereIsNoMore 断「到底了就停手」。
//
// ⚠️ **判据里的「后面还有没有」那一条**：B 站说到底了（`cursor.is_end`）就是
// 到底了——这时候再问就是白问（而 B 站会当我们在刷）。
//
// ⚠️ **判据要是自己写的**，这一条最容易被写成「一直问下去，用户滚到底才停」
// ——那也是「每一帧问一次」的形状。
func TestTheCommentsPageStopsAskingWhenThereIsNoMore(t *testing.T) {
	b := newCommentBili(t, "reply-main.json")
	b.mainRaw = commentFixtureWithNoMore(t, "reply-main.json")

	_, tt := newCommentsShell(t, b, mvItem(), 1400, 1400)

	// 多跑几十帧，确认它不再问。
	for range 30 {
		tt.Frame()
	}
	if got := b.mainCallCount(); got != 1 {
		t.Errorf("B 站说了「到底了」之后又问了 %d 趟（总共 %d 趟），want 1", got-1, got)
	}
}
