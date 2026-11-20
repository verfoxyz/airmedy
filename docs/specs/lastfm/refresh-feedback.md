# 任务：歌单刷新反馈（逐行入场、单次转圈、文字按钮）

> 状态：✅ 已完成（Go 刷新返回 `RefreshResult` 集合差；卡片刷新仅 `Changed=true` 播完成动画并打 `fresh` 标记；详情页逐行入场一次（280ms/40ms，首屏 20 行）+ weekly 本地差集；卡片移除更多菜单；顶部改为文字+图标按钮与 `Switch`；12 语言新增 `lastfm.refreshing`）
> 目的：让「刷新」有明确反馈——只有内容真变了才播放入场/转圈动画；同时简化卡片操作、强化顶部按钮
> 关联：`recommendation-lists.md`、`fix-recommendation-lists-ui.md`

---

## 1. 判定「真的刷新了」

- `RefreshRecommendationList` / `RefreshAllRecommendationLists` 返回刷新结果：

```go
type RefreshResult struct {
    Kind    string
    Added   int   // 新出现的 match_key 数
    Removed int   // 消失的 match_key 数
    Changed bool  // Added+Removed > 0
}
```

- 前端据此决定是否播放动画；`Changed=false` 时只有按钮的短加载态，不播放入场动画；
- 实现可用刷新前后 `match_key` 集合差集计算，无需额外表。

## 2. 逐行入场动画（详情页）

- 位置：`/lastfm/lists/:kind` 的曲目行；
- 触发：
  1. 在详情页点刷新且 `Changed=true` → 立即播放；
  2. 在卡片上刷新且 `Changed=true` → 给该列表打 `fresh` 标记（内存），下次进入详情页时播放一次，播放后清除；
- 效果：行从**左侧滑入 + 淡入**

```
from { opacity: 0; transform: translateX(-24px) }
to   { opacity: 1; transform: translateX(0) }
时长 280ms，ease-out，逐行延迟 40ms
```

- 只对首屏可见行加延迟（最多 20 行），其余行直接显示，避免长列表排队；
- 动画期间不阻塞播放/点击；
- `prefers-reduced-motion`：跳过动画；
- 同一列表同一刷新事件只播放一次（`animationToken` 递增，避免重复触发）。

## 3. 卡片刷新按钮

- 单卡刷新按钮（右上角）保留；
- 刷新进行中：按钮旋转（现有）；
- **刷新完成且 `Changed=true`**：播放一次「转圈完成」动画（360° 快速旋转 400ms 后停止，或换成对勾 600ms 后复原），只播一次；
- `Changed=false`：不播放完成动画，只恢复静止。

## 4. 移除卡片「更多」

- 删除卡片 hover 浮层中的「⋯ 更多」按钮；
- 卡片上只保留：播放全部、随机播放、单卡刷新；
- 原先「更多」里的「刷新全部」不再从卡片触发，避免误操作——右上角已有「刷新全部」；
- 右键菜单同样移除「刷新全部」，只保留「刷新此歌单」。

## 5. 顶部操作改为文字 + 图标

顶部工具栏改为：

```
[↻ 刷新全部]   [自动刷新 ◉]（开关 + 文字）
```

- 「刷新全部」：`RefreshCw` 图标 + 文案，按钮样式（描边/次级按钮），刷新中图标旋转、文案变「刷新中…」；
- 「自动刷新」：`Switch` + 文案「自动刷新」，开关状态持久化（现有 localStorage 逻辑保留）；
- 两者都使用 12 语言 key（`lastfm.refresh_all` 已有，新增 `lastfm.auto_refresh`）；
- 窄屏时可只留图标但保留 `aria-label`/`title`。

## 6. 测试

**Go**

- 刷新前后集合相同 → `Changed=false`；
- 新增/删除行 → `Added/Removed` 正确、`Changed=true`；
- 刷新失败 → 不返回结果、保持旧内容（回归）。

**前端**

- 详情页 `fresh` 标记触发一次入场动画，再次进入不重复；
- 刷新按钮完成动画只在 `Changed=true` 时播放；
- 卡片不再有「更多」按钮与「刷新全部」入口；
- 顶部按钮含文字与图标，刷新中状态正确；
- `prefers-reduced-motion` 无动画。

**人工**

1. 卡片刷新且内容变化 → 进入详情页行依次滑入一次；
2. 内容未变 → 无入场动画、无完成动画；
3. 详情页刷新 → 行依次入场；
4. 顶部「刷新全部」「自动刷新」文字清晰、可点击。

## 7. 验收

- 自动：§6 全绿；
- 人工：§7 四条成立；
- 误触卡片「更多」导致全量刷新的路径不存在。

## 8. 风险

- 逐行延迟在长列表可能造成“排队感”，需限制只对首屏行生效；
- `fresh` 标记是内存态，应用重启后丢失（可接受）；
- 顶部按钮变宽，窄屏需换行或仅图标。
