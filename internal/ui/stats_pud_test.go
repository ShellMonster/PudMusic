package ui

// 听歌统计页的 Acoustic Studio 样式与四档周期切换测试。

import (
	"testing"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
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
