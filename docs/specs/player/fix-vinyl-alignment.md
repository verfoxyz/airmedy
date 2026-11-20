# Bug：全屏封面与唱片中心不对齐、暂停时封面缩小

> 状态：待开工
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

### 2.2 全屏不随暂停缩放

- `PlayerArtwork` 新增可选 prop `pausedScale?: boolean`（默认 `true`，保持迷你播放器/底栏行为）；
- 全屏传入 `:paused-scale="false"` → 始终 `scale-100`；
- 或者给唱片加同样的 `scale-[0.80]`（不推荐，缩小唱片观感差）。

### 2.3 校验对齐

- 封面与唱片都相对 **stage 中心**定位；
- 覆盖 hover 探出：封面 `-translate-x-12%`、唱片 `translateX 8%` 属于设计内的相对位移，不要求中心重合；
- 退出 hover、进入唱片模式时两者中心应完全一致。

## 3. 测试

**前端**

- 暂停时封面类名不含 `scale-[0.80]`（全屏）；
- 迷你播放器/底栏仍保留暂停缩小（回归）；
- FullScreenPlayer 中 PlayerArtwork 不含 `-translate-y-4`；
- 封面与唱片容器都相对 stage 居中（`className` 断言）；
- 切换模式后 stage 尺寸不变（回归）。

**人工**

1. 播放/暂停切换 → 封面大小不变，唱片大小一致；
2. 悬停探出后移开 → 封面回到唱片同一中心；
3. 切到唱片模式 → 唱片正好在封面原来的位置。

## 4. 验收

- 自动：§3 全绿；
- 人工：§3 三条成立。

## 5. 风险

- `PlayerArtwork` 新增 prop 要覆盖其它调用点（Home 卡片等）默认行为不变；
- 去掉 `-translate-y-4` 可能影响全屏封面与下方文字间距，需要目检调整 gap。
