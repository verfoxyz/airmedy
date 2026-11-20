# 任务：云端搜索结果为每行加右键菜单

> 状态：✅ 已完成（2026-11-20）
> 完成内容：`CatalogResults.vue` 增加 `rowMenu`（右键任意行）；菜单固定为 播放 / 添加到队列 / 开始电台 / 添加到歌单▸ / 保存到资料库（已入库为收藏，任务中为「下载中…」置灰）/ 仍然下载（仅阻塞行可用）/ 复制「艺人 - 标题」/ 复制来源信息；不可用项置灰；`ContextMenu` 统一支持 Escape 与外部滚动关闭。§1 的「复制来源链接」按实测契约改为「复制来源信息」（复制 `provider/external_id`，插件 `catalog.search` 不返回网页 URL）。
> 目的：云端搜索结果目前只有行内按钮，右键无菜单；补齐与本地/Last.fm 一致的常用操作
> 关联：`cloud-search-sources`、`row-context-menu.md`（Last.fm 版）、`CatalogResults.vue`

---

## 1. 菜单项（固定顺序）

| 分组 | 菜单项 | 可用条件 |
|---|---|---|
| 播放 | 播放 | `row.downloadable` 或 `local_track_id` |
| 播放 | 添加到队列 | 同上 |
| 播放 | 开始电台 | 有 `artists[0]` 且 `title` |
| 资料库 | 添加到歌单 ▸ | 可播（子菜单列出手动歌单） |
| 资料库 | 保存到资料库 / 收藏 | 未入库且可播 → 保存；已入库 → 收藏 |
| 资料库 | 强制下载 | 行被阻塞（`no_resolver` / 不可下载）时可用 |
| 信息 | 复制「艺人 - 标题」 | 总是可用 |
| 信息 | 复制来源链接（如有） | `row.external_id` 非空 |

- 不可用项**置灰**，不隐藏；
- 状态为 `in_library` 时，播放仍可用（播本地文件）；
- `downloading` 行：保存项置灰，显示「下载中」。

## 2. 行为

- 右键行任意位置打开菜单（`@contextmenu.prevent`）；
- 菜单位置跟随鼠标，超出窗口时自动翻转（复用现有 `useContextMenu`）；
- 菜单关闭：点击外部、Esc、滚动；
- 与行内按钮共用同一批处理函数（`emit('play' | 'radio' | 'favorite' | 'add-to-playlist' | 'force-download')`），避免逻辑分叉。

## 3. 实现

- `CatalogResults.vue`：
  - 引入 `useContextMenu`，新增 `rowMenu`；
  - 行容器加 `@contextmenu.prevent="(e) => openRowMenu(e, row)"`；
  - `openRowMenu` 按 §1 构造 `ContextMenuItem[]`，动作直接 `emit`；
- 「添加到歌单」复用现有 `openPlaylistMenu`；
- 「保存到资料库」：无本地行时调用现有保存路径（`catalogStore.save` / 行内保存按钮同一函数）；
- 「复制」用 `navigator.clipboard.writeText`，失败静默。

## 4. 测试

**前端**

- 菜单项顺序与分组；
- 不可下载行：播放/队列/歌单置灰，强制下载可用；
- `in_library` 行：显示「收藏」，播放可用；
- 点击各项触发对应 emit；
- 子菜单展开歌单并触发添加；
- 复制动作写入剪贴板；
- 菜单在行下方打开、Esc 关闭。

**人工**

1. 云端搜索 → 右键任意行 → 菜单出现；
2. 播放/队列/电台/歌单/保存/收藏均生效；
3. 不可下载行置灰正确，强制下载可用；
4. 复制得到「艺人 - 标题」。

## 5. 验收

- 自动：§4 全绿；
- 人工：§5 四条成立；
- 云端行右键与本地行/Last.fm 行体验一致。

## 6. 风险

- 强制下载对无解析源的行可能失败，需要在菜单项上保留提示（tooltip/说明）；
- 菜单与行内按钮的可用条件必须共用同一判定函数，避免两处不一致；
- 复制接口在 WebView2 需要用户手势，已在右键动作内满足。
