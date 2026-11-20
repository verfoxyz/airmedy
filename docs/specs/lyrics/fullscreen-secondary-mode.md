# 任务：全屏歌词增加「原文 / 翻译 / 罗马化」单选

> 状态：✅ 已完成（2026-11-20）
> 完成内容：新增 `useLyricsSecondary`（模式、对齐、可用性、方向键、罗马化开关）与 `components/lyrics/LyricsSecondaryControl.vue`；抽屉改为消费两者；`PlayerLyrics` 接收完整 `Lyric`，全屏普通/沉浸两面板共享三选一控件（Teleport 到 `#fullscreen-lyrics-actions`）；不可用项置灰并带 `player.secondary_no_translation` / `player.secondary_unsupported` 提示；新增两个 key 的 12 语言文案。自动测试见 `useLyricsSecondary.spec.ts`、`LyricsSecondaryControl.spec.ts`、`PlayerLyrics.spec.ts`、`LyricsDrawer.spec.ts`。
> 现象：歌词抽屉已有三选一的辅助行控件，全屏歌词没有，且全屏只拿到 `lyrics.content`，翻译数据在传递中丢失
> 关联：`LyricsDrawer.vue`（已有实现）、`PlayerLyrics.vue`、`ImmersiveLyricsPanel`、`useLyricTranslation`、`useRomanization`

---

## 1. 现状

- 抽屉：`appStore.lyricsSecondaryMode`（`none | translation | romanization`）+ `secondaryOptions` + 键盘左右切换，已经完整；
- 全屏：只有 `RomanizationToggle`（单开关），且 `FullScreenPlayer.vue` 只把 `store.lyrics?.content` 传给面板，`translation_content` 完全没传下去；
- 因此全屏既没有翻译，也无法与罗马化互斥。

## 2. 目标

全屏歌词（普通与沉浸两种面板）与抽屉行为一致：

| 选项 | 显示 |
|---|---|
| 原文 | 不显示第二行 |
| 翻译 | 原文下方显示音源自带翻译（`translation_content`） |
| 罗马化 | 原文下方显示罗马化文本 |

- 单选，三项；不可用项**置灰**（无翻译 / 该语言不支持罗马化）；
- 选择**持久化**在 `appStore.lyricsSecondaryMode`，与抽屉共用同一偏好；
- 选了但本曲不支持 → 不显示第二行、不自动改写偏好（与抽屉一致）。

## 3. 实现

### 3.1 数据传递

- `FullScreenPlayer.vue` 改为把整个歌词对象传给面板：

```vue
<PlayerLyricsPanel :lyrics="store.lyrics" ... />
<ImmersiveLyricsPanel :lyrics="store.lyrics" ... />
```

- `PlayerLyrics.vue` / `PlayerLyricsPanel.vue` / `ImmersiveLyricsPanel.vue` 的 prop 由 `lyrics?: string` 改为 `lyrics?: LyricsDTO`，内部继续用 `content` 解析，同时把 `translation_content` 交给新的组合函数；
- 兼容：若面板内部仍有 `content` 字符串用法，增加 `content` 计算属性，避免大改。

### 3.2 抽公共逻辑（抽屉与全屏共用）

把 `LyricsDrawer.vue` 中的辅助行逻辑抽成：

- `frontend/src/composables/useLyricsSecondary.ts`
  - 输入：`isSynced`、`syncedLines`、`plainLines`、`translationContent`、`lineTimes`
  - 输出：`mode`、`translatedLines`、`romanizationSecondary`、`translationAvailable`、`romanizationAvailable`、`secondaryLines`、`options`、`select(mode)`、`onKeydown`
- `frontend/src/components/lyrics/LyricsSecondaryControl.vue`
  - 三选一按钮组（`role="radiogroup"`，`aria-checked`），禁用项带 title 提示；
  - 抽屉与全屏都用它。

抽屉改为消费上述两者，行为不变（重构，不改 UI）。

### 3.3 全屏接入

- 全屏歌词面板里的 `RomanizationToggle` 替换为 `LyricsSecondaryControl`；
- 仍然 Teleport 到 `#fullscreen-lyrics-actions`（现有挂载点），保持位置一致；
- 选择「罗马化」时确保 `romanizationStore.enabled=true`（沿用抽屉的 watch 逻辑，抽到组合函数里）。

### 3.4 交互细节

- 点击任一可用项即切换；
- 键盘左右方向键在可用项间循环（抽屉已有，抽出来后共享）；
- 不可用项不响应点击，鼠标悬停显示禁用原因（`player.secondary_no_translation` / `player.secondary_unsupported`）；
- 切换后立即生效，不需要重新打开歌词。

## 4. 国际化

新增 key（12 语言同改）：

- `player.secondary_no_translation`（本曲无翻译）
- `player.secondary_unsupported`（该语言不支持罗马化）

已有 `player.secondary_none / secondary_translation / secondary_romanization` 复用。

## 5. 测试

**前端**

- `useLyricsSecondary`：有翻译/无翻译、罗马化支持/不支持、偏好为不支持项时 `mode` 回落 `none`；
- `LyricsSecondaryControl`：三项渲染、禁用态、点击不触发禁用项、方向键循环；
- `PlayerLyrics`：传入带 `translation_content` 的歌词 → 选翻译显示第二行；选罗马化调用 romanize；
- 全屏：控件出现在 `#fullscreen-lyrics-actions`；
- 抽屉：重构后原用例全绿。

**人工**

1. 全屏打开歌词 → 出现三选一；
2. 有翻译的曲目选「翻译」→ 下方出现翻译；
3. 纯日语曲目选「罗马化」→ 出现罗马化；
4. 无翻译曲目「翻译」置灰；
5. 关闭再打开、切歌后偏好保持。

## 6. 验收

- 自动：§5 全绿；
- 人工：§6 五条成立；
- 抽屉行为无回归。

## 7. 风险

- 全屏两种面板（普通/沉浸）+ 迷你歌词的数据结构统一，改动面比“只加按钮”大，需要逐处验证；
- 翻译行数与原文不一致时按索引对齐（现有 `useLyricTranslation` 已处理），不要新增第二套对齐逻辑；
- 高对比歌词模式（`highContrastLyrics`）与沉浸模式都要接入，不能只改其中一条分支。
