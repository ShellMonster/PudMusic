package ui

// 听歌统计页的 Acoustic Studio 样式与四档周期切换测试。

import (
	"strconv"
	"testing"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
)

func TestTheStatsPageShowsTheFourStripCellsAndThreeSections(t *testing.T) {
	tt := statsShotShell(t, false, seedShotStats)
	for _, want := range []string{
		"听歌统计", "近 7 天", "近 30 天", "今年", "全部",
		"累计收听时长", "听过曲目数", "连续听歌", "活跃天数",
		"收听时长分布", "单位：分钟", "最常听的歌手", "单曲循环 Top 5", "整组播放", "今天",
	} {
		if !tt.HasText(want) {
			t.Errorf("统计页上没有 %q，文字有 %q", want, tt.Texts())
		}
	}
}

func TestTheStatsLoopRowsSayHowManyTimesTheyPlayed(t *testing.T) {
	tt := statsShotShell(t, false, seedShotStats)
	if !tt.HasText("本机播放 ") {
		t.Errorf("单曲循环那一列没有「本机播放 N 次」，文字有 %q", tt.Texts())
	}
	if !tt.HasText("播放 / 弹幕") { // 曲目表头
		t.Errorf("单曲循环上面没有曲目表头，文字有 %q", tt.Texts())
	}
}

// TestTheStatsPeriodSwitcherFiltersRealData 锁定四档周期切换（近 7 天 / 近 30 天 / 今年 / 全部）
// 切到不同周期时真实统计数据跟着切换，并支持点击「整组播放」把 Top 5 加入队列。
func TestTheStatsPeriodSwitcherFiltersRealData(t *testing.T) {
	now := time.Now()
	today := now.Format("2006-01-02")
	old20d := now.AddDate(0, 0, -20).Format("2006-01-02")
	local := flacPath(t)
	b, tt := statsPlayShell(t, func(a *app.App) {
		a.SeedListeningStatsForTest(app.ListeningStats{
			Days: map[string]*app.StatsDayStat{
				today: {Ms: 1_800_000, Plays: 3, Completed: 2, Tracks: map[string]*app.StatsTrackStat{
					"mv:BVrecent|c1": {Ms: 1_800_000, Plays: 3, Title: "近七天那首", Artist: "UP甲", ArtistMid: 1},
				}},
				old20d: {Ms: 7_200_000, Plays: 15, Completed: 10, Tracks: map[string]*app.StatsTrackStat{
					"local:" + local: {Ms: 7_200_000, Plays: 15, Title: "二十天前那首", Artist: "UP乙", ArtistMid: 2, Local: true},
				}},
			},
			Tracks: map[string]*app.StatsTrackStat{
				"mv:BVrecent|c1": {Ms: 1_800_000, Plays: 3, Title: "近七天那首", Artist: "UP甲", ArtistMid: 1},
				"local:" + local: {Ms: 7_200_000, Plays: 15, Title: "二十天前那首", Artist: "UP乙", ArtistMid: 2, Local: true},
			},
			Artists: map[int64]*app.StatsArtistStat{
				1: {Name: "UP甲", Ms: 1_800_000, Plays: 3},
				2: {Name: "UP乙", Ms: 7_200_000, Plays: 15},
			},
		})
	})

	// 默认近 7 天：只有近七天那首，没有 20 天前那首。
	if !tt.HasText("近七天那首") {
		t.Fatalf("默认近 7 天未显示「近七天那首」，文字有 %q", tt.Texts())
	}
	if tt.HasText("二十天前那首") {
		t.Errorf("默认近 7 天不该出现 20 天前的曲目")
	}

	// 切到「近 30 天」：两首都在。
	if err := tt.Click("近 30 天"); err != nil {
		t.Fatalf("点不到「近 30 天」：%v", err)
	}
	tt.Frame()
	if !tt.HasText("二十天前那首") || !tt.HasText("近七天那首") {
		t.Errorf("切到近 30 天后未同时展示两首曲目，文字有 %q", tt.Texts())
	}

	// 点「整组播放」：两首歌一起进队列。
	if err := tt.Click("整组播放"); err != nil {
		t.Fatalf("点不到「整组播放」：%v", err)
	}
	tt.Frame()
	if got := len(b.s.app.Queue().Items()); got != 2 {
		t.Errorf("点「整组播放」后队列有 %d 首，want 2", got)
	}
}

// TestStatsBarValueLabelsSitStrictlyAboveBarTops 锁定 1200×800 停靠右侧工作栏时，
// 「收听时长分布」每根非零柱体上方的分钟数值底边均严格位于柱顶上方（lbl.Y + lbl.H <= barTop - 1），
// 且满高柱数值不被图表顶边裁切。
// 回归说明：此前数值标签纵坐标沿用虚拟坐标 × scaleX（1200px 下 8px 间距被压到 ~5px，小于 13px 字高），
// 导致柱顶数值直接压在柱体顶端（尤其「今天」的「30」被青色柱帽腰斩）。
func TestStatsBarValueLabelsSitStrictlyAboveBarTops(t *testing.T) {
	now := time.Now()
	// 7 天覆盖常规值（30/37/44/51/58/65）与近满高柱（179，避免与纵轴刻度「180」重名），数字各不相同便于按文本精确定位。
	dayMins := []int{179, 65, 58, 51, 44, 37, 30}
	st := app.DefaultSettings("")
	st.InspectorOpen = true
	s, tt := statsShotShellOpts(t, false, func(a *app.App) {
		days := map[string]*app.StatsDayStat{}
		for i, m := range dayMins {
			// dayMins[0] 是 6 天前，dayMins[6] 是今天。
			d := now.AddDate(0, 0, -(len(dayMins) - 1 - i)).Format("2006-01-02")
			ms := int64(m) * 60_000
			days[d] = &app.StatsDayStat{
				Ms: ms, Plays: 5, Completed: 4,
				Tracks: map[string]*app.StatsTrackStat{
					"mv:BV1|c1": {Ms: ms, Plays: 5, Title: "夜曲", Artist: "林俊杰", ArtistMid: 1001},
				},
			}
		}
		a.SeedListeningStatsForTest(app.ListeningStats{
			Days: days,
			Tracks: map[string]*app.StatsTrackStat{
				"mv:BV1|c1": {Ms: 3_600_000, Plays: 35, Title: "夜曲", Artist: "林俊杰", ArtistMid: 1001},
			},
			Artists: map[int64]*app.StatsArtistStat{
				1001: {Name: "林俊杰", Ms: 3_600_000, Plays: 35},
			},
		})
	}, withSettings(st))
	if !s.inspectorOpen || s.inspectorDrawnW <= 0 {
		t.Fatalf("1200×800 停靠右侧工作栏用例要求工作栏已停靠展开：open=%v drawnW=%.1f", s.inspectorOpen, s.inspectorDrawnW)
	}

	chartBox, ok := tt.Find("近 7 天收听分钟数")
	if !ok {
		t.Fatalf("找不到统计柱状图区域，文字有 %q", tt.Texts())
	}
	img := tt.Image()
	pal := tok.Of(BuildTheme(app.DefaultSettings(""), false))
	barColor := rgbaOf(pal.LineStrong)
	todayColor := rgbaOf(pal.Accent)

	findChartLabel := func(txt string) (rect struct{ X, Y, W, H float32 }, ok bool) {
		for _, a := range tt.AccessAll() {
			b := a.Bounds
			if a.Name == txt && b.X+b.W/2 >= chartBox.X+16 && b.Y >= chartBox.Y-20 && b.Y < chartBox.Y+chartBox.H {
				return struct{ X, Y, W, H float32 }{b.X, b.Y, b.W, b.H}, true
			}
		}
		return rect, false
	}

	for i, m := range dayMins {
		txt := strconv.Itoa(m)
		lbl, ok := findChartLabel(txt)
		if !ok {
			t.Fatalf("在柱状图内找不到第 %d 根柱子的分钟数值 %q，文字有 %q", i, txt, tt.Texts())
		}
		if lbl.Y < chartBox.Y {
			t.Errorf("柱 %d（%s 分钟）数值顶边 %.1f 超出图表顶边 %.1f", i, txt, lbl.Y, chartBox.Y)
		}
		wantCol := barColor
		if i == len(dayMins)-1 {
			wantCol = todayColor
		}
		// 沿着柱体中段水平采样 5 像素宽、从图表顶边向下扫描实际绘制像素，
		// 跳过 1px 抗锯齿字边缘与横网格线，定位该柱真实的屏幕柱顶 barTop。
		cx := int(lbl.X + lbl.W/2)
		barTop := -1
		for y := int(chartBox.Y); y < int(chartBox.Y+chartBox.H); y++ {
			solid := true
			for dx := -2; dx <= 2; dx++ {
				if colorDist(img.RGBAAt(cx+dx, y), wantCol) > 6 {
					solid = false
					break
				}
			}
			if solid {
				barTop = y
				break
			}
		}
		if barTop < 0 {
			t.Fatalf("在柱 %d（%s 分钟）中心 x=%d 未找到颜色 %v 的柱体像素", i, txt, cx, wantCol)
		}
		if lblBottom := lbl.Y + lbl.H; lblBottom > float32(barTop)-1 {
			t.Errorf("柱 %d（%s 分钟）数值底边 %.1f 与柱顶 %d 重叠或贴边（want ≤ %d）",
				i, txt, lblBottom, barTop, barTop-1)
		}
	}
}
