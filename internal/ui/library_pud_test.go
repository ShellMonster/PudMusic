package ui

// 稍后再看 / 历史记录的原型样式（T7）：行高、「专辑」列的文字、按日分组、日期范围弹层。

import (
	"testing"
)

// TestTheLaterRowsAreSixtyHighAndShowHowFarYouGot 钉住稍后再看的行：高 60（原型 `.trow`），
// 页头有「全部播放」「清除已看完」，表格并排展示「投稿日期」「加入时间」。
func TestTheLaterRowsAreSixtyHighAndShowHowFarYouGot(t *testing.T) {
	f := newLibFake(t).withLater(1, 2, "甲", "乙")
	tt, s := libraryShell(t, f, laterPath)
	waitFrames(t, tt, "把内容拉回来", func() bool { return rowsShown(&s.laterPage) == 2 })
	tt.Frame()

	a, ok1 := tt.Find("甲")
	b, ok2 := tt.Find("乙")
	if !ok1 || !ok2 {
		t.Fatalf("行没画出来，文字有 %q", tt.Texts())
	}
	if d := b.Y - a.Y; d < 59.5 || d > 60.5 {
		t.Errorf("两行相隔 %.1f，want 60（原型 .trow 高 60）", d)
	}
	for _, want := range []string{"稍后再看", "全部播放", "清除已看完", "投稿日期", "加入时间"} {
		if !tt.HasText(want) {
			t.Errorf("稍后再看上没有 %q，文字有 %q", want, tt.Texts())
		}
	}
}

// TestTheHistoryIsGroupedByDay 钉住历史记录按日分组：组头「今天」「N 首」，行里带行内进度读数与「HH:MM 播放」，
// 页头有「记录播放历史」与「全部续播」。
func TestTheHistoryIsGroupedByDay(t *testing.T) {
	f := newLibFake(t).withHistory(1, 754, 2700, "甲", "乙")
	tt, s := libraryShell(t, f, historyPath)
	waitFrames(t, tt, "把内容拉回来", func() bool { return rowsShown(&s.historyPage) == 2 })
	tt.Frame()

	for _, want := range []string{"最近播放", "记录播放历史", "全部续播", "上次进度", "收听时间", "今天", "2 首", "12:34 / 45:00", "21:04 播放", "全部时间"} {
		if !tt.HasText(want) {
			t.Errorf("历史记录上没有 %q，文字有 %q", want, tt.Texts())
		}
	}
}

// TestTheDayHeadDoesNotWearTheSelectedRowsColor 钉住「点组里第一首时组头不变色」。
//
// 组头（「今天」「N 首」）属于**这一天**这一组，不属于「这一首」：第一首被选中时
// 框架给那一行铺的 AccentText 白字**不许漏到组头上**——漏了的话「今天」两个字
// 会在页面上变成选中字色（跟着歌曲选中走），而它和选中一点关系都没有。
//
// 判据是**组头那一块矩形里的像素**：选中第一首之后，那一块里不许出现选中行的
// 字色（`AccentText`）和选中行的底色。只断「组头还在」断不出这条——字还在，
// 只是颜色错了。
func TestTheDayHeadDoesNotWearTheSelectedRowsColor(t *testing.T) {
	f := newLibFake(t).withHistory(1, 754, 2700, "甲", "乙")
	tt, _ := libraryShell(t, f, historyPath)
	waitFrames(t, tt, "把内容拉回来", func() bool { return tt.HasText("今天") })
	tt.Frame()

	head, ok := tt.Find("今天")
	if !ok {
		t.Fatalf("组头没画出来，文字有 %q", tt.Texts())
	}
	if err := tt.Click("甲"); err != nil {
		t.Fatalf("点不到第一首：%v，文字有 %q", err, tt.Texts())
	}
	tt.Frame()

	img := tt.Image()
	// 🔴 **只数主色「红」像素**：选中字色是白（`AccentText` = 灰阶，组头自己的
	// 正文 / 底也是灰阶，相减判不出来）；选中底色是主色红（R 明显 > G/B）。
	// 判据是「组头里出现主色像素」——那一块本该全是中性灰。
	red := 0
	for y := int(head.Y); y < int(head.Y+head.H); y++ {
		for x := int(head.X); x < int(head.X+head.W); x++ {
			c := img.RGBAAt(x, y)
			if int(c.R)-int(c.B) > 30 && int(c.R)-int(c.G) > 20 {
				red++
			}
		}
	}
	if red != 0 {
		t.Errorf("选中第一首后组头里有 %d 个主色像素——组头跟着选中走了", red)
	}
	// 守住判据本身：组头上确实画了字（不然上面那一圈是恒绿）。
	if !tt.HasText("今天") {
		t.Fatalf("断言跑完组头不见了，文字有 %q", tt.Texts())
	}
}

// TestTheDateRangePopoverListsThePresets 钉住日期范围弹层：按钮上写「全部时间」，点开后是
// 原型的五个预设加开始 / 结束两个输入框。
func TestTheDateRangePopoverListsThePresets(t *testing.T) {
	f := newLibFake(t).withHistory(1, 754, 2700, "甲")
	tt, _ := libraryShell(t, f, historyPath)
	tt.Frame()
	if err := tt.Click("全部时间"); err != nil {
		t.Fatalf("点不到日期范围：%v，文字有 %q", err, tt.Texts())
	}
	tt.Frame()
	for _, want := range []string{"按日期筛", "今天", "最近 7 天", "最近 14 天", "最近 30 天", "不按日期筛", "应用"} {
		if !tt.HasText(want) {
			t.Errorf("弹层里没有 %q，文字有 %q", want, tt.Texts())
		}
	}
}

// TestLaterClearViewedRequiresConfirmation 锁定稍后再看「清除已看完」保留二次确认弹窗，
// 未点确认前绝不向接口发出删除请求。
func TestLaterClearViewedRequiresConfirmation(t *testing.T) {
	f := newLibFake(t).withLater(1, 2, "甲", "乙")
	tt, s := libraryShell(t, f, laterPath)
	waitFrames(t, tt, "把内容拉回来", func() bool { return rowsShown(&s.laterPage) == 2 })
	tt.Frame()

	if err := tt.Click("清除已看完"); err != nil {
		t.Fatalf("点「清除已看完」：%v，文字有 %q", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("删除已观看完的视频？") {
		t.Fatalf("点「清除已看完」没有弹出确认框，文字有 %q", tt.Texts())
	}
	if calls := f.callsOf("/x/v2/history/toview/del"); calls != 0 {
		t.Fatalf("还没点确认就发出了 %d 次删除请求", calls)
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点取消：%v", err)
	}
	tt.Frame()
	if tt.HasText("删除已观看完的视频？") {
		t.Errorf("点取消后确认弹窗仍未关闭")
	}
}
