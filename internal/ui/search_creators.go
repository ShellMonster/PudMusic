package ui

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/imgcache"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/leading"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/list"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/egoist/mygo/ui"
)

type creatorResult struct {
	items []app.SearchItem
	total int
	err   error
}

type creatorPreview struct {
	keyword string
	cancel  context.CancelFunc
	result  <-chan creatorResult
	items   []app.SearchItem
	total   int
	err     error
	fetch   func(context.Context, string) ([]app.SearchItem, error)

	// pageMu 护着预览拿到的那一整页：预览问的和「UP 主」标签第 1 页是同一个请求，
	// 点「查看全部」时直接复用，不再发第二遍。
	pageMu      sync.Mutex
	page        app.SearchPage
	pageKeyword string
	pageValid   bool
}

// verificationBadgeRadius keeps the certification badge circular while matching
// its 18px diameter on compact creator cards.
const verificationBadgeRadius = 9

// storePage 记下预览那一次请求的整页（`uniqueCreators` 截断之前的那一份）。
func (p *creatorPreview) storePage(keyword string, page app.SearchPage) {
	p.pageMu.Lock()
	p.page, p.pageKeyword, p.pageValid = page, keyword, true
	p.pageMu.Unlock()
}

// takePage 取走预览那一次请求的整页：只给同一个词的第 1 页，取一次就清掉。
func (p *creatorPreview) takePage(keyword string) (app.SearchPage, bool) {
	p.pageMu.Lock()
	defer p.pageMu.Unlock()
	page, ok := p.page, p.pageValid && p.pageKeyword == keyword
	p.page, p.pageKeyword, p.pageValid = app.SearchPage{}, "", false
	if !ok {
		return app.SearchPage{}, false
	}
	return page, true
}

func (p *creatorPreview) stop() {
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	p.result = nil
}

// stopCreatorPreview 在离开「综合」标签时取消在途的相关 UP 主预览请求，并在换词时清掉过期缓存。
// 已完成的同词预览保留整页缓存，供「UP 主」标签第 1 页复用而不重复发请求。
func (s *Shell) stopCreatorPreview(keyword string) {
	p := &s.search.creators
	keyword = strings.TrimSpace(keyword)
	if p.result == nil && (p.keyword == "" || p.keyword == keyword) {
		return
	}
	p.stop()
	p.keyword, p.items, p.total, p.err = "", nil, 0, nil
}

func (s *Shell) syncCreatorPreview(keyword string) {
	p := &s.search.creators
	keyword = strings.TrimSpace(keyword)
	if p.keyword != keyword {
		p.stop()
		p.keyword, p.items, p.total, p.err = keyword, nil, 0, nil
		if keyword != "" && !s.closed {
			ctx, cancel := context.WithCancel(context.Background())
			p.cancel = cancel
			ch := make(chan creatorResult, 1)
			p.result = ch
			fetch := p.fetch
			query := app.SearchQuery{Tab: app.SearchTabUser, Keyword: keyword, Page: 1}
			go func() {
				var (
					items []app.SearchItem
					page  app.SearchPage
					err   error
				)
				if fetch != nil {
					items, err = fetch(ctx, keyword)
				} else {
					page, err = s.app.SearchOf().Page(ctx, query)
					items = page.Items
				}
				if ctx.Err() != nil {
					return
				}
				if err == nil {
					p.storePage(keyword, app.SearchPage{Items: items, HasMore: page.HasMore, Total: page.Total})
				}
				ch <- creatorResult{items: items, total: page.Total, err: err}
				s.wake.invalidate()
			}()
		}
	}
	if p.result != nil {
		select {
		case result := <-p.result:
			p.items = uniqueCreators(result.items)
			p.total = result.total
			p.err = result.err
			p.result = nil
			if p.cancel != nil {
				p.cancel()
			}
			p.cancel = nil
		default:
		}
	}
}

func uniqueCreators(items []app.SearchItem) []app.SearchItem {
	seen := make(map[string]bool, len(items))
	out := make([]app.SearchItem, 0, min(len(items), 8))
	for _, item := range items {
		if item.Item.Type != app.ItemTypeUser || item.Item.Bvid == "" || seen[item.Item.Bvid] {
			continue
		}
		seen[item.Item.Bvid] = true
		out = append(out, item)
		if len(out) == 8 {
			break
		}
	}
	return out
}

// creatorRetryAvailable 说「相关 UP 主加载失败」要不要给重试键。
func creatorRetryAvailable(err error) bool {
	if err == nil {
		return false
	}
	searchErr, ok := searchErrorOf(err)
	return !ok || searchErr.Retryable
}

// viewSearchCreatorSection 画「综合」标签里的「相关 UP 主」横向卡片条。
// 包含加载骨架、可重试失败入口与「查看全部 ›」切换 UP 主标签。
func (s *Shell) viewSearchCreatorSection(c *ui.Context, keyword string) {
	p := &s.search.creators
	if p.keyword != keyword {
		return
	}
	ty := tok.Of(c.Theme())
	loading := p.result != nil
	hasItems := len(p.items) > 0
	canRetry := !loading && !hasItems && creatorRetryAvailable(p.err)
	if !loading && !hasItems && !canRetry {
		return
	}

	ui.Column(c).Key("search:creators:sec").FillWidth().
		Margin(space.Px20, space.None, space.None, space.None).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).
			Margin(space.None, space.None, space.Px10, space.None).Children(func() {
			ui.Text(c, "相关 UP 主").FontSize(scale.Font(c, scale.Size16)).FontWeight(700).
				TextColor(ty.Text).SingleLine()
			if hasItems || loading {
				btn := ui.ButtonBase(c).Key("search:creators:more").Label("查看全部 UP 主").
					Padding(space.Px4, space.Px8).Radius(tok.R6)
				fg := ty.Text2
				if btn.Hovered() {
					btn = btn.Background(ty.Hover)
					fg = ty.Text
				}
				if btn.Children(func() {
					ui.Text(c, "查看全部 ›").FontSize(scale.Font(c, scale.Size12)).TextColor(fg).SingleLine()
				}).Clicked() {
					s.search.tab = searchTabUser
				}
			}
		})

		switch {
		case hasItems:
			s.viewCreatorStrip(c, p.items)
		case loading:
			s.viewCreatorSkeleton(c)
		case canRetry:
			btn := ui.ButtonBase(c).Key("search:creators:retry").Label("重试加载相关 UP 主").
				Padding(space.Px8, space.Px12).Radius(tok.R8).Background(ty.Surface).Border(1, ty.Line)
			if btn.Hovered() {
				btn = btn.Border(1, ty.LineStrong)
			}
			if btn.Children(func() {
				ui.Text(c, "相关 UP 主加载失败，点击重试").FontSize(scale.Font(c, scale.Size13)).
					TextColor(ty.Text2).SingleLine()
			}).Clicked() {
				p.keyword = ""
				s.wake.invalidate()
			}
		}
	})
}

// viewCreatorStrip 画紧凑横向 UP 主卡片条（对齐原型 `viewSearch` 里的 `.quick-card` UP 条，最多 8 个）。
func (s *Shell) viewCreatorStrip(c *ui.Context, items []app.SearchItem) {
	ty := tok.Of(c.Theme())
	ui.ScrollHorizontal(c).Key("search:creators").FillWidth().Height(68).
		Gap(space.Px10).Padding(space.None, space.None, space.Px4, space.None).
		ScrollbarStyle(horizontalRailScrollbarStyle()).Children(func() {
		for _, item := range items {
			item := item
			card := ui.ButtonBase(c).Key("search:creator:"+item.Item.Bvid).
				Label("打开 "+item.Title+" 的空间").Width(220).Height(62).Shrink(0).
				Padding(space.Px8, space.Px12).Gap(space.Px10).AlignItems(ui.Center).
				Radius(tok.R10).Background(ty.Surface)
			border := ty.Line
			if card.Hovered() {
				border = ty.LineStrong
			}
			card = card.Border(1, border)
			if card.Children(func() {
				ui.Box(c).Size(42, 42).Shrink(0).Children(func() {
					var cover pud.Cover
					if item.Cover != "" {
						cover = func(c *ui.Context, w, h, radius float32) {
							imgcache.ViewFlat(c, s.pageImages(), item.Cover, w, h, radius)
						}
					}
					pud.Avatar(c, item.Title, 42, ui.RGB(75, 79, 84), cover)
					if item.Verification == app.SearchVerificationPersonal || item.Verification == app.SearchVerificationOrganization {
						color := ui.RGB(229, 163, 39)
						label := "个人认证"
						if item.Verification == app.SearchVerificationOrganization {
							color, label = ui.RGB(48, 142, 204), "机构认证"
						}
						ui.Box(c).Absolute().Right(-2).Bottom(-2).Size(18, 18).
							Radius(verificationBadgeRadius).Background(color).Border(2, ty.Surface).
							Center().Label(label).Children(func() {
							ui.Text(c, "V").FontSize(10).FontWeight(700).TextColor(ui.RGB(255, 255, 255))
						})
					}
				})
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(func() {
					ui.Text(c, item.Title).FontSize(scale.Font(c, scale.Size13)).FontWeight(600).
						LineHeight(leading.Compact).TextColor(ty.Text).SingleLine().Ellipsis("…")
					sub := creatorSubText(item)
					if sub != "" {
						ui.Text(c, sub).FontSize(scale.Font(c, scale.Size11)).LineHeight(leading.Compact).
							TextColor(ty.Text3).SingleLine().Ellipsis("…").
							Margin(space.Px2, space.None, space.None, space.None)
					}
				})
			}).Clicked() {
				s.openSearchUser([]app.Item{item.Item})
			}
		}
	})
}

func creatorSubText(item app.SearchItem) string {
	var parts []string
	if item.Fans > 0 {
		parts = append(parts, list.PlayCountText(item.Fans)+" 粉丝")
	}
	switch item.Verification {
	case app.SearchVerificationPersonal:
		parts = append(parts, "个人认证")
	case app.SearchVerificationOrganization:
		parts = append(parts, "机构认证")
	}
	if len(parts) > 0 {
		return strings.Join(parts, " · ")
	}
	if s := strings.TrimSpace(item.Owner); s != "" {
		return s
	}
	return "点击进入空间"
}

// viewCreatorSkeleton 是相关 UP 主横向卡片条加载中的骨架（几何与真实卡片一致，避免落地跳动）。
func (s *Shell) viewCreatorSkeleton(c *ui.Context) {
	ty := tok.Of(c.Theme())
	ui.ScrollHorizontal(c).Key("search:creators:sk").FillWidth().Height(68).
		Gap(space.Px10).Padding(space.None, space.None, space.Px4, space.None).
		ScrollbarStyle(horizontalRailScrollbarStyle()).Children(func() {
		for i := 0; i < 4; i++ {
			ui.Row(c).Key(fmt.Sprintf("search:creator:sk:%d", i)).Width(220).Height(62).Shrink(0).
				Padding(space.Px8, space.Px12).Gap(space.Px10).AlignItems(ui.Center).
				Radius(tok.R10).Background(ty.Surface).Border(1, ty.Line).Children(func() {
				pud.Skeleton(c, fmt.Sprintf("search:creator:sk:%d:face", i), 42, 42, 21)
				ui.Column(c).Grow(1).MinWidth(0).Gap(space.Px6).Children(func() {
					pud.Skeleton(c, fmt.Sprintf("search:creator:sk:%d:name", i), 88, 13, tok.R4)
					pud.Skeleton(c, fmt.Sprintf("search:creator:sk:%d:sub", i), 116, 11, tok.R4)
				})
			})
		}
	})
}
