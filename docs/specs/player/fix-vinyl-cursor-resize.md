# Bug：全屏唱片缺少手型光标、窗口缩放时封面与唱片尺寸不同步

> 状态：✅ 已完成（唱片按钮加 `cursor-pointer`；`.fullscreen-vinyl-disc` 增加 700ms 同曲线宽高过渡，与封面同步；Vue 测试覆盖光标、过渡声明与旋转回归）
> 关联：`fullscreen-vinyl.md`、`fullscreen-vinyl-cards.md`

---

## 1. 手型光标

- 封面按钮内的 `PlayerArtwork` 带 `cursor-pointer`，所以悬停显示手型；
- 唱片模式的点击按钮（`data-test="fullscreen-vinyl"`）只有 `flex h-full w-full`，**没有 `cursor-pointer`**；
- Tailwind v4 preflight 下 `<button>` 默认 `cursor: default`，因此唱片上看不到可点击提示。

**修法**

- 给唱片按钮加 `cursor-pointer`；
- 同时给「悬停探出的唱片」区域加 `cursor-pointer` 也可（如果不是可点区域就不要加，避免误导）；
- 建议统一抽一个 `data-fullscreen-player-interactive` 的样式约定：所有可交互层 `cursor-pointer`。

## 2. 窗口缩放时尺寸过渡不一致

- 封面：`PlayerArtwork` 有 `transition-all duration-700 ease-[cubic-bezier(0.4,0,0.2,1)]`，高度随窗口平滑变化；
- 唱片：`.fullscreen-vinyl-disc` 的 `width/height: var(--fullscreen-artwork-size)`，只有 `will-change: transform`，**没有尺寸过渡** → 窗口缩放时瞬时跳变。

**修法**

- 给 `.fullscreen-vinyl-disc` 或外层容器加：

```css
transition: width 700ms cubic-bezier(0.4, 0, 0.2, 1),
            height 700ms cubic-bezier(0.4, 0, 0.2, 1);
```

- 转速动画在 `animation`，与 `transition` 不冲突（`transform` 由 animation 占用，尺寸由 transition 负责）；
- 若担心 resize 期间频繁过渡造成抖动，可只对 `width/height` 做过渡并在 `prefers-reduced-motion` 下关闭；
- 封面与唱片过渡曲线/时长需一致（700ms + 同一 cubic-bezier）。

## 3. 测试

**前端**

- 唱片按钮的 class 含 `cursor-pointer`；
- `.fullscreen-vinyl-disc` 的 class/CSS 含宽高过渡，且时长与封面一致；
- 既有旋转/暂停断言不受影响（回归）。

**人工**

1. 悬停唱片 → 手型光标；
2. 拖动窗口改变大小 → 封面与唱片同步缩放、速度一致；
3. 暂停/播放旋转仍正常。

## 4. 验收

- 自动：§3 全绿；
- 人工：§3 三条成立。
