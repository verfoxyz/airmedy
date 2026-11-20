# Bug：全屏封面与唱片中心不对齐、暂停时封面缩小

> 状态：✅ 已完成（全屏封面去掉 `-translate-y-4`，与唱片共用 stage 中心；`PlayerArtwork` 新增 `pausedScale`（默认 `true`），全屏传 `false` 暂停不再缩到 80%；Vue 测试覆盖位移、暂停缩放、默认行为回归）
> 现象：
> 1. 全屏页封面中心与唱片中心不在同一点；
> 2. 暂停时封面缩小（约 0.8），唱片不变。
> 关联：`fullscreen-vinyl.md`、`fix-vinyl-layout.md`

---

## 1. 原因

### 1.1 中心偏移

- 封面组件在 FullScreenPlayer 里带了 `class="-translate-y-4"`（上移 16px）；
- 唱片层用 `translate(-50%, -50%)` 相对 stage 中心定位；
- stage 本身是 `aspect-square` 居中 —— 于是封面比唱片高 16px，两中心不重合。

### 1.2 暂停缩放

- `PlayerArtwork` 内置播放态样式：`isPlaying ? 'scale-100' : 'scale-[0.80]'`；
- 唱片只切 `is-playing / is-paused`（动画播放状态），没有尺寸变化；
- 所以暂停时封面缩到 80%，与唱片尺寸不一致。

## 2. 修法

### 2.1 去掉封面位移

- 移除 FullScreenPlayer 中 `<PlayerArtwork class="-translate-y-4 …">` 的 `-translate-y-4`；
- 保留 `cursor-pointer`；
- 若其它布局依赖该偏移，改为在 stage 上给统一 padding，而不是只移动封面。

### 2.2 暂停时封面与唱片**一起**缩小

- 封面保持原有暂停行为：`isPlaying ? scale-100 : scale-[0.80]`（**不删**）；
- 唱片同步缩到 `0.80`，与封面完全一致；
- 唱片缩放必须加在**外层容器**（`.fullscreen-vinyl-peek`）上，而不是旋转中的 `.fullscreen-vinyl-disc`——否则 `rotate` 动画会与 `scale` 的 transform 互相覆盖；
- 外层的 inline transform 需合并：`translate(-50%, -50%) translateX(<hover 位移>) scale(<1 | 0.80>)`；
- 过渡时长与封面一致（`transition-all duration-700`），保证同时开始/结束；
- 若之前给 `PlayerArtwork` 加了 `pausedScale` prop，应移除全屏的 `:paused-scale="false"`（该 prop 可保留供其它页面使用，也可回退掉）。

### 2.3 校验对齐

- 封面与唱片都相对 **stage 中心**定位；
- 覆盖 hover 探出：封面 `-translate-x-12%`、唱片 `translateX 8%` 属于设计内的相对位移，不要求中心重合；
- 退出 hover、进入唱片模式时两者中心应完全一致。

## 3. 测试

**前端**

- 暂停时封面为 `scale-[0.80]`（全屏，保持原行为）；
- 暂停时唱片外层 transform 包含 `scale(0.8)`，播放时恢复 `scale(1)`；
- 两者过渡时长一致；
- FullScreenPlayer 中 PlayerArtwork 不含 `-translate-y-4`；
- 封面与唱片容器都相对 stage 居中（`className` 断言）；
- 切换模式后 stage 尺寸不变（回归）。

**人工**

1. 播放/暂停切换 → 封面与唱片**同时**缩小/放大，尺寸一致；
2. 悬停探出后移开 → 封面回到唱片同一中心；
3. 切到唱片模式 → 唱片正好在封面原来的位置。

## 4. 验收

- 自动：§3 全绿；
- 人工：§3 三条成立。

## 5. 风险

- `PlayerArtwork` 新增 prop 要覆盖其它调用点（Home 卡片等）默认行为不变；
- 去掉 `-translate-y-4` 可能影响全屏封面与下方文字间距，需要目检调整 gap。
