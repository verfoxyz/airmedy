# 任务：全屏封面与唱片改为「两张卡片」三态交互

> 状态：✅ 已完成（`vinylView: cover | half | vinyl` + `vinylPhase` 状态机、localStorage 持久化、双按钮热区、A↔B 450ms、B→C 三段 300/600ms、C→A 反向 900ms、C 悬停抬起，reduced-motion 直接跳终态；Vue 测试覆盖状态切换、热区、持久化、悬停、键盘与减动效）
> 目的：把现有的「封面 ↔ 唱片」二态切换升级为三态卡片式动画（封面 → 半叠 → 唱片）
> 关联：`fullscreen-vinyl.md`、`fix-vinyl-alignment.md`

---

## 1. 状态

| 状态 | 视觉 | 悬停行为 |
|---|---|---|
| `cover`（A） | 只有封面居中，唱片藏在封面后 | 封面略移，唱片探出一点（保留现状） |
| `half`（B） | 封面在左、唱片在右，重叠约 50% | 继续分开，露出大部分唱片 |
| `vinyl`（C） | 只有唱片居中 | 唱片轻微抬起（-4px）+ 阴影加深，无位移 |

- 封面与唱片直径相同：`var(--fullscreen-artwork-size)`；
- 层级：A/B 封面在上（z-2），C 唱片在上（封面移到 z-1）；
- 状态**持久保持**：切歌、退出全屏再进入都保持上次状态（存 `localStorage`，键 `player:vinylView`）。

## 2. 点击热区

| 状态 | 可点区域 | 结果 |
|---|---|---|
| A | 封面 | A → B |
| B | 封面 → A；唱片 → C | 二选一 |
| C | 唱片 | C → A（返回动画） |

- 点击区域用两个独立按钮实现（封面按钮、唱片按钮），在 A/C 下另一个按钮不渲染；
- 键盘：聚焦后 `Enter`/`Space` 等价点击；`aria-pressed` 表示是否处于非 A 状态；
- 动画播放期间（`animating=true`）**忽略所有点击**，动画结束再解锁。

## 3. 动画

所有位移基于 `--fullscreen-artwork-size`（D）的比例，使用 `transform` + `opacity`，700ms 内不阻塞主线程。

### 3.1 A → B（450ms）

- 封面：`translateX(-0.25D)`；
- 唱片：`translateX(+0.25D)`；
- 结束即 50% 重叠。

### 3.2 B 悬停（300ms）

- 封面：`translateX(-0.45D)`；
- 唱片：`translateX(+0.45D)`；
- 移出恢复 B 的 0.25D。

### 3.3 B → C（900ms，不可打断）

三段串行：

1. **分开**（300ms）：封面 `-0.52D`、唱片 `+0.52D`，两者无重叠；
2. **换层**（瞬时）：封面 `z-index` 降到唱片下面；
3. **收拢 + 缩小**（600ms）：两者回到中心，封面同步 `scale(1 → 0.6)`，最后 `opacity:0` 并 `display:none`。

### 3.4 C → A（900ms，不可打断）

三段串行：

1. **生成**（瞬时）：封面在唱片**后面**出现，`scale(0.6)`、`opacity:0`；
2. **分开 + 放大**（450ms）：封面 `-0.52D`、唱片 `+0.52D`，封面 `scale(0.6 → 1)`、`opacity(0 → 1)`；
3. **合拢**（450ms）：两者回到中心，封面回到 z-2。

### 3.5 悬停（C）

- `translateY(-4px)` + 阴影从 `0 18px 50px` 加深到 `0 26px 64px`，200ms；
- 不做水平位移。

## 4. 减少动态效果

`prefers-reduced-motion: reduce`：

- 所有过渡时长改为 0（直接跳到终态）；
- 唱片不旋转（沿用现有规则）。

## 5. 实现要点

- `FullScreenPlayer.vue` 增加 `vinylView: 'cover' | 'half' | 'vinyl'` 与 `vinylAnimating: boolean`；
- 用 `transitionend`（或 setTimeout 兜底）解锁 `vinylAnimating`；
- 位移用 CSS 变量 `--vinyl-offset` / `--vinyl-scale`，避免大量内联条件类；
- 唱片旋转仍在外层 `.fullscreen-vinyl-disc`，**缩放/位移加在外层容器**，避免与 `rotate` 冲突；
- 状态持久化写入 `localStorage`，初始化时读取（非法值回退 `cover`）。

## 6. 测试

**前端**

- 初始按持久化状态渲染（默认 A）；
- A 点封面 → 进入 B；B 点封面 → A；B 点唱片 → C；C 点唱片 → A；
- 动画期间点击被忽略（`vinylAnimating` 为真时点击无效）；
- B 悬停产生更大位移，移出恢复；
- C 悬停抬起 + 阴影，无位移；
- 切歌 / 重新进入全屏保持状态；
- `prefers-reduced-motion` 下无动画；
- 键盘 Enter/Space 等价。

**人工**

1. 三态切换动画流畅、无重叠错位；
2. B 状态两个热区点击分别去 A / C；
3. C 状态点击唱片能完整回到 A；
4. 重启应用后仍保持上次状态。

## 7. 验收

- 自动：§6 全绿；
- 人工：§7 四条成立；
- 三态动画结束位置与设计一致（重叠 50%、无重叠、居中）。

## 8. 风险

- 三段动画期间状态与 CSS 过渡可能不同步，需要用统一的动画状态机而非堆叠 `setTimeout`；
- 状态持久化要在“切歌”场景验证不会重置；
- 动画时长在低端设备可能掉帧，保持 `transform/opacity` 属性并避免布局抖动。
