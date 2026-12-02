# Domain Docs

How the engineering skills should consume this repo's domain documentation when exploring the codebase.

## Before exploring, read these

- **`GLOSSARY.md`** at the repo root, or
- **`GLOSSARY-MAP.md`** at the repo root if it exists: it points at one `GLOSSARY.md` per context. Read each one relevant to the topic.
- **`docs/adr/`**: read ADRs that touch the area you're about to work in. In multi-context repos, also check `src/<context>/docs/adr/` for context-scoped decisions.

If any of these files don't exist, **proceed silently**. Don't flag their absence; don't suggest creating them upfront. The `/domain-modeling` skill (reached via `/grill-with-docs` and `/improve-codebase-architecture`) creates them lazily when terms or decisions actually get resolved.

## File structure

Single-context repo (most repos):

```
/
├── GLOSSARY.md
├── docs/adr/
│   ├── 0001-event-sourced-orders.md
│   └── 0002-postgres-for-write-model.md
└── src/
```

Multi-context repo (presence of `GLOSSARY-MAP.md` at the root):

```
/
├── GLOSSARY-MAP.md
├── docs/adr/                          ← system-wide decisions
└── src/
    ├── ordering/
    │   ├── GLOSSARY.md
    │   └── docs/adr/                  ← context-specific decisions
    └── billing/
        ├── GLOSSARY.md
        └── docs/adr/
```

## Use the glossary's vocabulary

When your output names a domain concept (in an issue title, a refactor proposal, a hypothesis, a test name), use the term as defined in `GLOSSARY.md`. Don't drift to synonyms the glossary explicitly avoids.

If the concept you need isn't in the glossary yet, that's a signal: either you're inventing language the project doesn't use (reconsider) or there's a real gap (note it for `/domain-modeling`).

## Flag ADR conflicts

If your output contradicts an existing ADR, surface it explicitly rather than silently overriding:

> _Contradicts ADR-0007 (event-sourced orders), but worth reopening because…_

## Current UI & Workspace Vocabulary

Until a root `GLOSSARY.md` is created, use these canonical terms when discussing or modifying the desktop UI (`internal/ui/`):

| Term | Chinese / UI Name | Scope & Source |
|---|---|---|
| **4+1 Workspace Shell** | 主工作区（4+1 壳） | Grouped collapsible/resizable Sidebar (`sidebar.go`), Minimal Topbar (`navbar.go`), Center Stage (`router.go`), Dockable Context Rail (`inspector.go`), and Bottom Player Dock (`playbar.go`). |
| **Context Rail** | 右侧上下文工作栏 | Unified right panel (`inspector.go`, `drawer_state.go`) hosting Queue / Lyrics / Comments / Parts tabs. Defaults to collapsed (`DefaultInspectorOpen = false`); docks inline at `winW >= 1060` and falls back to an overlay drawer below `1060`. |
| **Bottom Player Dock** | 底部播放坞 | 72px bottom dock (`playbar.go`, `playbar_pud.go`) with full-width top scrubber and integrated Quality/EQ, Rate/Sleep, Parts, Download, Lyrics, and Queue controls. |
| **3-Mode Full-Screen Stage** | 三态全屏舞台 | Always-dark (`tok.Full`) full-window player (`fullplayer.go`, `fullplayer_stage.go`) switching between **Lyrics Stage** (2-column wide or compact header + full-width lyrics at `≤ 1024`), **MV Cinema**, and **Spectrum & EQ Studio**, plus an independent **Cover Wall** toggle. |
| **Desktop Floating Lyrics** | 桌面悬浮歌词 | Standalone transparent always-on-top `Panel` window (`desktop_lyrics.go`, `StateKey: "desktop-lyrics"`) with 1/2-line toggle, karaoke highlight, hover playback controls, and click-through lock (`SetIgnoreMouseEvents`). Must tear down via `closePerWindow()`, never `Shell.Close()`. |
| **Dual-Form Mini Player** | 双形态迷你播放器 | Transparent always-on-top `Panel` window (`miniplayer.go`), mutually exclusive with the main window, switching between Card mode (with expandable lyrics curtain) and Compact Bar mode. |
| **macOS Notch Player** | macOS 刘海播放器 | Always-present macOS top-center `Panel` window (`notch.go`) aligned with Acoustic Studio tokens (`tok`): click-through collapsed wings (cover + spectrum) expanding into a playback card on pointer hover. |
| **Acoustic Studio Tokens** | 声学工作台令牌 | Theme palette and sizing system (`internal/ui/widgets/tok`) supporting light/dark modes and four accent presets: `neutral` (墨黑极简), `cobalt` (声学钴蓝), `rose` (玫瑰红), and `dynamic` (跟随封面). |
| **Redesigned Page Domains** | 重构业务页面 | Discover Home (`homepage.go`), Unified Search (`searchpage.go`), Collection (`collectionpage.go`), Local Library (`localmusic.go`), Downloads (`downloadlist.go`), History (`history.go`), Watch-Later (`later.go`), Following (`followview.go`), Dynamic Feed (`dynamicfeed.go`), UP Space (`upspace.go`), Listening Stats (`stats_page.go`), Settings Center (`settings_page.go`), and QR Login (`login.go`). |
