package ui

import "github.com/ShellMonster/PudMusic/internal/app"

// normalizeInspectorTab 把上下文工作栏的页签名规整到四个合法值之一。
func normalizeInspectorTab(tab string) string {
	switch tab {
	case app.InspectorTabQueue, app.InspectorTabLyrics, app.InspectorTabComments, app.InspectorTabParts:
		return tab
	default:
		return app.DefaultInspectorTab
	}
}

// persistInspector 把用户主动切换的 Context Rail 开关与当前页签落盘。
func (s *Shell) persistInspector() {
	open := s.inspectorOpen
	tab := normalizeInspectorTab(s.inspectorTab)
	_, _ = s.app.UpdateSettings(func(st *app.Settings) {
		st.InspectorOpen = open
		st.InspectorTab = tab
	})
}

// syncInspectorFlags 在普通窗口模式下同步兼容字段 drawerOpen / commentsOpen，
// 让 playbar、快捷键、菜单等现有调用方继续读取到准确状态。
func (s *Shell) syncInspectorFlags() {
	if s.full.open {
		return
	}
	s.drawerOpen = s.inspectorOpen && s.inspectorTab == app.InspectorTabQueue
	s.commentsOpen = s.inspectorOpen && s.inspectorTab == app.InspectorTabComments
	s.lastDrawerOpen = s.drawerOpen
	s.lastCommentsOpen = s.commentsOpen
}

// syncInspectorState 每帧在绘制之前同步 Context Rail 状态：
//   - 首帧从 Settings.InspectorOpen / InspectorTab 初始化（窄窗不自动弹出模态浮层挡住页面）；
//   - 兼容外部直接读写 drawerOpen / commentsOpen 的旧路径（如 notfound.go 与测试）；
//   - 进出全屏播放器时隔离满屏覆盖抽屉与主工作区停靠栏。
func (s *Shell) syncInspectorState(winW float32) {
	if !s.inspectorInited {
		s.inspectorInited = true
		if !s.inspectorTouched && !s.drawerOpen && !s.commentsOpen {
			st := s.app.SettingsSnapshot()
			s.inspectorOpen = st.InspectorOpen && (winW <= 0 || inspectorDocksInline(winW))
			s.inspectorTab = normalizeInspectorTab(st.InspectorTab)
		}
	}
	if s.inspectorTab == "" {
		s.inspectorTab = app.DefaultInspectorTab
	}

	if s.full.open {
		if !s.wasFullOpen {
			// 刚进入全屏：重置浮层阶段机，让满屏覆盖抽屉按自身阶段独立滑入；
			// 不清掉外部显式置位的 drawerOpen / commentsOpen（经由 openFullPlayer 进入时
			// 由 openFullPlayer 主动收起，避免主工作区停靠栏自动弹出挡住满屏）。
			s.wasFullOpen = true
			s.drawerPhase = drawerGone
			s.commentsPhase = drawerGone
		}
		s.lastDrawerOpen = s.drawerOpen
		s.lastCommentsOpen = s.commentsOpen
		return
	}

	if s.wasFullOpen {
		// 刚退出全屏：收掉满屏覆盖抽屉的阶段，回到主工作区 Context Rail 的记忆状态。
		s.wasFullOpen = false
		s.drawerPhase = drawerGone
		s.commentsPhase = drawerGone
		s.syncInspectorFlags()
		return
	}

	// 兼容直接改写 drawerOpen / commentsOpen 的旧路径（例如 notfound.go 或单测）。
	if s.drawerOpen != s.lastDrawerOpen {
		s.inspectorTouched = true
		if s.drawerOpen {
			s.inspectorOpen = true
			s.inspectorTab = app.InspectorTabQueue
			s.commentsOpen = false
		} else if s.inspectorTab == app.InspectorTabQueue {
			s.inspectorOpen = false
		}
	}
	if s.commentsOpen != s.lastCommentsOpen {
		s.inspectorTouched = true
		if s.commentsOpen {
			s.inspectorOpen = true
			s.inspectorTab = app.InspectorTabComments
			s.drawerOpen = false
		} else if s.inspectorTab == app.InspectorTabComments {
			s.inspectorOpen = false
		}
	}
	s.syncInspectorFlags()
}

// toggleInspectorTab 切换右侧 Context Rail 的指定页签：
// 若当前已停靠/展开且就在该页签，则收起；否则展开并切换到该页签，同时持久化。
func (s *Shell) toggleInspectorTab(tab string) {
	tab = normalizeInspectorTab(tab)
	s.inspectorInited = true
	s.inspectorTouched = true
	if s.inspectorOpen && s.inspectorTab == tab {
		s.inspectorOpen = false
	} else {
		s.inspectorOpen = true
		s.inspectorTab = tab
	}
	s.syncInspectorFlags()
	s.persistInspector()
	s.wake.invalidate()
}

// setInspectorTab 展开右侧 Context Rail 并切换到指定页签，同时持久化。
func (s *Shell) setInspectorTab(tab string) {
	tab = normalizeInspectorTab(tab)
	s.inspectorInited = true
	s.inspectorTouched = true
	s.inspectorOpen = true
	s.inspectorTab = tab
	s.syncInspectorFlags()
	s.persistInspector()
	s.wake.invalidate()
}

// closeInspector 收起右侧 Context Rail 并持久化。
func (s *Shell) closeInspector() {
	s.inspectorInited = true
	s.inspectorTouched = true
	s.inspectorOpen = false
	s.syncInspectorFlags()
	s.persistInspector()
	s.wake.invalidate()
}

// openQueueDrawer 打开播放列表：全屏时开满屏覆盖抽屉，普通窗口下驱动 Context Rail 到 queue 页签。
func (s *Shell) openQueueDrawer() {
	if s.full.open {
		s.commentsOpen = false
		s.drawerOpen = true
		s.lastDrawerOpen = true
		s.lastCommentsOpen = false
		return
	}
	s.setInspectorTab(app.InspectorTabQueue)
}

// toggleQueueDrawer 切换播放列表。
func (s *Shell) toggleQueueDrawer() {
	if s.full.open {
		if s.drawerOpen {
			s.drawerOpen = false
		} else {
			s.commentsOpen = false
			s.drawerOpen = true
		}
		s.lastDrawerOpen = s.drawerOpen
		s.lastCommentsOpen = s.commentsOpen
		return
	}
	s.toggleInspectorTab(app.InspectorTabQueue)
}

// openCommentsDrawer 打开评论：全屏时开满屏覆盖抽屉，普通窗口下驱动 Context Rail 到 comments 页签。
func (s *Shell) openCommentsDrawer() {
	if s.full.open {
		s.drawerOpen = false
		s.commentsOpen = true
		s.lastDrawerOpen = false
		s.lastCommentsOpen = true
		return
	}
	s.setInspectorTab(app.InspectorTabComments)
}

// closeQueueDrawer 关闭播放列表的用户意图。
func (s *Shell) closeQueueDrawer() {
	if s.full.open {
		s.drawerOpen = false
		s.lastDrawerOpen = false
		return
	}
	s.closeInspector()
}

// closeCommentsDrawer 关闭评论抽屉的用户意图。
func (s *Shell) closeCommentsDrawer() {
	if s.full.open {
		s.commentsOpen = false
		s.lastCommentsOpen = false
		return
	}
	s.closeInspector()
}
