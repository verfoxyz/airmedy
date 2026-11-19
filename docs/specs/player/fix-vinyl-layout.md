# Bug：全屏唱片模式三个问题（尺寸、布局塌陷、暂停回正）

> 状态：✅ 已完成（封面与唱片共用 `--fullscreen-artwork-size`；stage 显式 aspect-square + 固定宽度，唱片/按钮按变量居中且可点击，切模式不下移下方元素；旋转始终应用动画，暂停用 `animation-play-state: paused` 冻结角度，reduced-motion 下不旋转；Vue 测试覆盖尺寸、布局、暂停与回归）
> 现象：
> 1. 唱片比封面略大；
> 2. 切到唱片模式后整列元素上移，且唱片点不到；
> 3. 暂停时唱片“回正”（旋转角度归零）。
> 关联：`fullscreen-vinyl.md`、`catalog/ui`

---

## 1. 尺寸不一致

- 封面：`PlayerArtwork :max-size="24"` + `-translate-y-4`；
- 唱片：`.fullscreen-vinyl-disc { width: min(22rem, 58vh) }`；
- 两套尺寸来源，视觉偏大。

**修法**

- 抽共享尺寸变量（如 `--fullscreen-artwork-size: min(24rem, …)`），封面与唱片都用它；
- 唱片 `width/height` = 该变量，`aspect-ratio: 1`；
- 保留封面原有位移，唱片与之视觉居中一致（必要时两者同时应用同一 translate）。

## 2. 布局塌陷 + 无法点击

原因：

- 封面按钮 `v-show="!vinylMode"` → 切换后 `display:none`，stage 高度塌为 0；
- 唱片层是 `absolute inset-0`，没有高度可依；
- 唱片按钮 `h-full w-full` 同样是 0 高度，点击无效。

**修法**

1. stage 尺寸显式化：`aspect-square` + 共享宽度变量，或封面在唱片模式下用 `invisible`（保留占位）；
2. 唱片容器不再依赖 `inset-0` 撑高：使用固定尺寸 + `absolute left-1/2 top-1/2 -translate-x-1/2 -translate-y-1/2` 居中；
3. 唱片按钮覆盖唱片实体（与唱片同尺寸），确保 `pointer-events: auto`；
4. 下方元素位置不受模式影响（可用快照/固定尺寸验证）。

## 3. 暂停回正

原因：

- `.is-playing` 控制 `animation`；暂停移除 class → 动画撤销 → `transform` 回到 0deg。

**修法（二选一）**

1. CSS：始终应用动画，用 `animation-play-state: paused` 暂停（需保留 class、按状态单独加 `paused` 类）；
2. JS：暂停时读取 `getComputedStyle` 的 matrix，写回内联 `transform`，再移除动画。

- `prefers-reduced-motion` 时不旋转，但仍保持当前角度（不闪回）。

## 4. 测试

**前端**

- 唱片尺寸与封面尺寸一致（断言同一 CSS 变量/计算值）；
- 切换模式后，下方元素 `getBoundingClientRect().top` 不变；
- 唱片模式点击唱片 → 切回封面；
- 暂停后 `transform` 保留非零旋转（不回 0）；
- 恢复播放继续旋转；
- 切歌保持模式（回归）。

**人工**

1. 悬停 → 探出；点击 → 唱片与封面同尺寸、无上移；
2. 点击唱片任意位置 → 可切回；
3. 暂停 → 停在当前角度；继续播放 → 继续转。

## 5. 验收

- 自动：§4 全绿；
- 人工：§5 三条成立；
- 切换模式不引起布局位移，暂停不回正。

## 6. 风险

- `animation-play-state` 方案会让动画一直存在（低开销），但要注意 `prefers-reduced-motion` 分支；
- 固定尺寸在窄屏需要 clamp，避免超出容器。
