# 右键菜单不应被无关滚动关闭

> 状态：✅ 已完成（关闭判定迁入 `useContextMenu`：锚点离开文档、页面级滚动、锚点祖先滚动才关闭；无关滚动与菜单自身子菜单滚动保持打开；`TrackTable`/`QueueTrackList` 的 ad-hoc 关闭已删除；新增 `useContextMenu.spec.ts`，`catalog/ui/README.md` 契约已更新；人工 UI 验收未执行）
> 类型：Bug 修复（交互契约变更）
> 影响面：全应用 18 个右键菜单入口
> 交付对象：未参与本次讨论的编程 AI
> 复核记录（2026-12-02）：定向 vitest 26 项全绿、`vue-tsc --noEmit` 退出 0。全量 vitest 曾有
> 14 个 spec 文件 206 项失败，根因是 Node 26 的实验性 `localStorage` 遮蔽了 jsdom 的存储
> （与本次改动无关，把源文件还原到修复前版本重跑同样是 206 失败）；已在
> `frontend/vitest.config.ts` 用 `poolOptions.threads.execArgv` 关闭该实验特性修好，详见
> `docs/windows-build.md` §7。剩余 3 项属 `SyncedLyricsView`/`PlainLyricsView` 的次行歌词遗留。
> 本规格 §7 的人工 UI 验收由用户执行。

---

## 1. 背景与现象

播放带时间轴歌词的歌曲时，在任意列表上打开右键菜单，下一次歌词行切换（或任意
自动跟随滚动）会让菜单自己关掉，用户必须重新右键。菜单越靠近滚动频繁的界面
（歌词面板、队列、正在播放列表）越容易复现；但根因与歌词无关，任何与菜单锚点
没有祖先关系的滚动都会误关。

期望：菜单只在**真正会移动它锚点的滚动**发生后关闭。

---

## 2. 已验证的代码事实（不是推测）

| 位置 | 事实 |
|---|---|
| `frontend/src/components/ContextMenu.vue:114-132` | `onMounted` 里 `window.addEventListener('scroll', onScroll, true)`；`onScroll` 对任何 `props.visible` 状态下的滚动事件，只要目标不在 `menuEl`/`submenuEl` 内就 `emit('close')`。第 114-116 行注释说明原意是「滚动 = 锚点跑掉了」 |
| `frontend/src/composables/useContextMenu.ts:22-29` | `open(e, items)` 只记录 `e.clientX/clientY`，**完全没有保留锚点元素**，因此 `ContextMenu.vue` 无法判断滚动是否影响锚点，只能一律关闭 |
| `frontend/src/components/SyncedLyricsView.vue:164`、`LyricsDrawer.vue:192`、`MiniPlayerLyrics.vue:134` | 歌词各自滚动自己的内层 `scrollContainer`，由 `useLyricsScrollMotion.ts:30-49` 用 rAF 逐帧写 `container.scrollTop` → 每次换行发几十个 `scroll` 事件，捕获阶段冒泡到 window |
| `frontend/src/components/TrackTable.vue:242-248` | 第二条独立关闭路径：表体 `@scroll` 处理里直接 `trackContextMenu.value?.close()` |
| `frontend/src/components/QueueTrackList.vue:78` | 第三条：队列列表 `@scroll="trackContextMenu?.close()"` |
| `frontend/src/components/TrackTable.vue:234-265`、`QueueTrackList.vue:29`、`VirtualizedGrid.vue:50`、`TrackTable.vue:242-246` | 其它无关滚动源：跟随当前播放行、跟随键盘选区、网格重排、表头 `scrollLeft` 同步 |
| 全仓库 | 没有 Radix 的 `Menu` / `ContextMenu` / `Popover` / `DismissableLayer`；所有右键菜单都是这一个自定义 `ContextMenu.vue`。`packages/ui/src/MarqueeText.vue` 的跑马灯用 `transform` 不用滚动，不受影响 |
| `frontend/src/components/settings/MobileDevicesSettings.vue:129` | 存在用 `new MouseEvent('click', ...)` 合成事件开菜单的调用方，该事件的 `target` 为 `null` |
| `frontend/src/components/ContextMenu.spec.ts:109-113` | 现有测试 `closes when the page scrolls outside the menu` 锁死了当前的错误行为，必须改写 |
| `catalog/ui/README.md:192-193` | 现有契约文字：「The shared `ContextMenu` closes on an outside click, Escape, and any scroll outside itself」——本次要改的就是这句 |

渲染 `<ContextMenu>` 的 18 个位置（无需逐个改动，见 §3.2 选型理由）：
`AlbumGrid`、`AlbumListView`、`EQPanel`、`GroupedAlbumList`、`PlaylistGrid`、
`SidebarPlaylists`、`StickyDetailBar`、`TrackContextMenu`、`catalog/CatalogResults`、
`player/PlayerQuickSettingsMenu`、`settings/MobileDevicesSettings`、`AlbumDetailView`、
`ArtistDetailView`、`ComposerDetailView`、`GenreDetailView`、`LastFmListView`、
`PlaylistDetailView`、`SearchView`。

---

## 3. 方案

### 3.1 关闭规则（唯一权威定义）

在菜单打开期间，捕获到 `scroll` 事件时，按下列顺序判定，**命中即关闭并停止判定**：

1. 本实例没有可解析的锚点（合成事件、编程式开菜单、`open()` 未拿到元素）→ **关闭**
   （保守回退，保持与今日行为一致）。
2. 锚点已脱离文档（`!document.contains(anchor)`）→ **关闭**。虚拟列表回收行、
   列表数据刷新都属于这一类。
3. 滚动目标是 `document` / `window`（页面级滚动）→ **关闭**。
4. 滚动目标就是菜单自身或其子菜单（`menuEl.contains(target) || submenuEl.contains(target)`）
   → **保持打开**，继续判定下一条之前先返回。
5. 滚动目标是锚点的祖先元素（`anchor` 的 `parentNode` 链上出现该目标）→ **关闭**，
   它确实把锚点移走了。纵向、横向滚动同等对待。
6. 其余情况 → **保持打开**。歌词面板、队列自动跟随、另一个分栏、表头同步
   都落在这里。

规则不含任何「歌词」「队列」之类的白名单，纯按 DOM 关系判定。

### 3.2 逻辑落点：`useContextMenu.ts`，不是 `ContextMenu.vue`

锚点只有在 `open(e, items)` 那一刻可知，而 `ContextMenu.vue` 只收到 `x/y/items/visible`。
若走「给 `ContextMenu.vue` 加 `anchor` prop」的路线，需要把 prop 穿过 18 个渲染点 +
16 个 `contextMenu.open(...)` 调用点，改动面大且容易漏。

因此：**把滚动关闭逻辑从 `ContextMenu.vue` 移进 `useContextMenu.ts`**。
composable 已经在每个调用方手里，`open()` 天然拿得到事件，无需任何透传。

- `ContextMenu.vue`：删除第 114-132 行的 `onScroll` 函数与其 `scroll` 捕获监听
  （`keydown`/Escape 监听保留不动，子菜单 `overflow-y-auto` 保留）。
- `useContextMenu.ts`：
  - `useContextMenu()` 内新增 `anchor: Ref<Element | null>`（模块内部状态，可不导出；
    导出亦可，但不要成为 `ContextMenu.vue` 的 prop）。
  - `open(e, items)`：解析锚点
    `const el = e.target instanceof Node ? e.target : e.currentTarget instanceof Node ? e.currentTarget : null`
    → 存下 `anchor`；按 §3.1 规则在 `window` 上注册一次
    `addEventListener('scroll', onScroll, true)`。
  - `close()`：移除监听、把 `anchor` 置 `null`（否则持有已脱离文档的节点，违反
    `AGENTS.md` §2.6 内存规则）。
  - 重复 `open()` 必须先解绑上一次监听再绑定（同一实例可被连续开合）。
  - `onScroll` 判定见 §3.1，命中就 `close()`。
  - 用 `getCurrentScope()?.onScopeDispose(...)` 或等价手段兜底卸载，遵循 §2.6
    「`addEventListener` 必须保存并调用对应的 `removeEventListener`，且用同一函数引用」。

### 3.3 删除 ad-hoc 关闭路径（收敛为单一来源）

- `frontend/src/components/TrackTable.vue:242-248`：`handleScroll` 里删掉
  `trackContextMenu.value?.close()`，**保留** 表头 `scrollLeft` 同步。
- `frontend/src/components/QueueTrackList.vue:78`：删掉
  `@scroll="trackContextMenu?.close()"`，其余 class 与结构不变。

这两处删除后行为不劣化：表体/队列滚动是锚点的祖先滚动容器，§3.1 第 5 条会关闭。

---

## 4. 范围与非目标

**范围**

- §3 的三处文件改动：`useContextMenu.ts`、`ContextMenu.vue`、
  `TrackTable.vue`、`QueueTrackList.vue`。
- 相应测试改写与新增（§5）。
- `catalog/ui/README.md:192-193` 契约文字更新（§6）。

**非目标**

- 不改菜单的定位/重排：菜单保持打开时**位置不动**，不做跟随锚点重定位。
- 不暂停歌词、队列、表格的自动跟随滚动。用户已确认「照常滚动」，
  只是不再把它们的滚动当关闭信号。
- 不改 Escape、外部点击（`ContextMenu.vue:140` 的透明遮罩）、点击菜单项的关闭路径。
- 不改 `useTrackContextMenu` / `usePlaylistContextMenu` / `useAlbumContextMenu` /
  `useLastFmRowMenu` 等菜单项内容。
- 不引入 Radix 菜单，不把 `ContextMenu` 搬进 `packages/ui`。
- 不刷新 `docs/specs/roadmap/remaining-tasks.md`（该文件已过时：它写下一个迁移是
  `000098`，仓库实际已 `000113` 以上，且 Step 1–3 已完成）。属于独立文档任务。

---

## 5. 测试

无数据库迁移、无新增 i18n 文案、无后端改动。

`frontend/src/components/ContextMenu.spec.ts`

- 改写第 109-113 行 `closes when the page scrolls outside the menu`：该断言现在只对
  **页面级**滚动成立。改为在 `useContextMenu` 层测（见下），或在组件层用带锚点的
  真实 DOM 层级测。
- 保留第 115-131 行 `stays open while its own submenu scrolls`。

新增 `frontend/src/composables/useContextMenu.spec.ts`（Vitest + `@vue/test-utils`，
与同目录其它 spec 风格一致）。每个用例都要在真实 DOM 里搭出层级，例如
`container.appendChild(anchor)`，再对 `container` / `anchor` 派发
`new Event('scroll', { bubbles: true })`。用例：

1. 无关容器（锚点的兄弟节点）滚动 → `visible` 仍为 `true`。
2. 锚点的祖先滚动容器滚动 → 关闭。
3. 锚点横向滚动（`scrollLeft` 变化的同一容器）→ 关闭。
4. 锚点被移出文档后发生的任意滚动 → 关闭。
5. `window.dispatchEvent(new Event('scroll'))`（`event.target` 为 window）→ 关闭。
6. 合成 `new MouseEvent('contextmenu')`（`target` 为 `null`）→ 任何滚动都关闭（回退分支）。
7. 连续两次 `open()` 后关闭，再滚动 → 不再有多余监听（`removeEventListener` 生效，
   用 `vi.spyOn(window, 'removeEventListener')` 或计数断言）。
8. `close()` 后 `anchor` 被置空（不残留节点引用）。
9. 焦点/Escape 行为回归：确认 §3.2 删除监听没有连带删掉 Escape 关闭。

回归（现有 spec，确认改动没打破既有断言）

- `frontend/src/components/TrackTable.spec.ts`（表头 `scrollLeft` 同步用例，第 30-52 行）。
- `frontend/src/components/QueueTrackList.spec.ts`。
- `frontend/src/components/ContextMenu.spec.ts` 全量、各菜单 composable 的 spec。

命令按项目文档执行（Windows 环境约束见 `docs/windows-build.md`，不要在 Git Bash 里直接
调 `wails3 task verify`）：`vue-tsc --noEmit` + 相关 vitest；本次无 Go 改动，
仍跑一遍 `go build ./...` 以确认基线。

---

## 6. Catalog 更新

`catalog/ui/README.md:192-193` 现文：

> The shared `ContextMenu` closes on an outside click, Escape, and any scroll outside
> itself (its own submenu scrolls freely).

改为描述 §3.1 的锚点感知契约，要点必须写清：判定归属在 `useContextMenu`
（不是组件 prop），以及「无锚点时回退为任何滚动都关」。属于 §8 更新阈值里的
user-visible behaviour + 跨层契约，必须在同一改动内完成。

---

## 7. 人工验收（必须真跑 UI，不能只过测试）

前置：播放一首带时间轴歌词的曲目，把歌词面板（右侧抽屉或全屏播放器）打开，
让歌词持续自动滚动。

对**每一个**入口重复：右键打开菜单 → 等 2 个以上歌词行切换 → 断言菜单仍打开、
位置未偏移、菜单项可点击并正确执行。

- [ ] `TrackTable` 歌曲列表行（主界面，歌词抽屉打开）
- [ ] 全屏播放器内的列表行（`FullScreenPlayer.vue:506` 与 `SyncedLyricsView` 同屏）
- [ ] 底部 `PlayerFooter` 当前曲目
- [ ] 队列抽屉行（`QueueTrackList`，队列自动跟随当前播放行时）
- [ ] 歌单详情行 / 歌单网格 / 侧栏歌单
- [ ] 专辑详情、艺人详情、作曲家详情、流派详情、`StickyDetailBar`
- [ ] 专辑网格 `AlbumGrid` / `AlbumListView` / `GroupedAlbumList`
- [ ] Last.fm 列表行、云端搜索行（`catalog/CatalogResults`）
- [ ] EQ 预设（`EQPanel`）、播放器快捷设置（`PlayerQuickSettingsMenu`）
- [ ] 移动设备设置（`MobileDevicesSettings`，合成事件入口）

关闭侧仍要成立（避免修过头）：

- [ ] 菜单打开时**自己滚动那一张列表**（鼠标滚轮划过被右键的那一行所在容器）→ 菜单关闭。
- [ ] 菜单打开时把窗口本身滚动（页面级滚动的界面）→ 菜单关闭。
- [ ] 菜单打开时鼠标移出菜单再滚轮 → 菜单关闭。
- [ ] 菜单/子菜单自身 `overflow-y-auto` 滚动 → 保持打开。
- [ ] Escape、点击遮罩、点击菜单项 → 依旧关闭，且滚动监听被释放。
- [ ] 虚拟列表长表：右键后滚动该表，行被回收 → 关闭且不报错。
- [ ] 打开/关闭菜单多次后切歌，无内存或监听器泄漏迹象。

主题检查：本次不动颜色，无需 light/dark/black 复核。

---

## 8. 假设 / 待确认 / 风险

**已确认的用户决定**（不要再改动方向）

- 采用锚点感知规则，不做歌词白名单，也不做跟随重定位。
- 窗口级滚动与锚点脱离文档 → 都关闭。
- 菜单保持打开期间歌词照常自动滚动。
- 删除 `TrackTable` / `QueueTrackList` 的 ad-hoc 关闭，收敛为单一来源。
- 拿不到锚点时保守回退为「任何滚动都关」。

**假设**（未逐一向用户确认，按代码事实推定）

- 一个时刻只有一个菜单实例可见。多个 `useContextMenu()` 实例理论上可同时可见，
  但现有透明遮罩（`ContextMenu.vue:140`）已阻止这种叠加，本次不额外处理。
- `e.target` 对于真实鼠标事件必然是 `Element`（而非文本节点），所以祖先链判定成立。

**风险**

- **回归面最广的一处**：删除两条 ad-hoc 关闭后，若某张表的滚动容器与锚点之间
  隔着非 DOM 父级（例如锚点被 `Teleport` 出去、或虚拟列表把行渲染在另一个滚动容器
  里），§3.1 第 5 条会漏判 → 表现为「该关不关」。**必须在 §7 的关闭侧清单逐条实测**，
  不能只依赖单元测试。
- 列表数据刷新（非滚动触发）会把锚点移出文档 → 菜单关闭。这与今日行为一致，但触发
  原因从「滚动」变成「脱离文档」，验收时不要误判成新 bug。
- 菜单保持打开期间歌词继续滚动，视觉上菜单可能与滚动的歌词面板争夺注意力；
  用户已确认接受，若反馈不佳，后续可考虑「菜单打开时暂停跟随」，但那属于新需求。
- jsdom 的 `scroll` 事件 `target` 与浏览器差异（`window.dispatchEvent(new Event('scroll'))`
  的 `target` 是 `window` 而非 `document`）→ §5 用例 5 需同时接受 `window` 与
  `document` 两个判定分支，代码里也要两个都覆盖。

---

## 9. 完成标志

1. `vue-tsc --noEmit` 无错、相关 vitest（含新增 `useContextMenu.spec.ts`）全绿；
2. 歌词自动滚动期间右键菜单不再被关闭，且 §7 关闭侧清单逐条实测通过；
3. `ContextMenu.vue` 不再持有 `scroll` 捕获监听，全应用只有一处滚动关闭判定；
4. `catalog/ui/README.md` 契约已更新；
5. 单独一个 Conventional Commit，类型 `fix`、scope `ui`
   （例：`fix(ui): keep context menus open for unrelated scrolls`）。
