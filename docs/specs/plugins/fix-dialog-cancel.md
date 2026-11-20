# Bug：插件导入对话框点取消会显示 RuntimeError

> 状态：✅ 已完成（新增 `isDialogCancelled`；插件导入/导出、下载目录、歌词目录、库文件夹与 M3U8 导入的对话框取消均静默，真实错误照常显示）
> 现象：设置 → 插件 →「导入插件」→ 在文件对话框点取消，页面出现 `RuntimeError: cancelled by user`
> 关联：`import-plugin.md`、`export-plugin.md`

---

## 1. 原因

`PluginsSettings.vue` 的 `importPlugin()`：

```ts
try {
  const path = await PluginService.SelectPluginArchive()
  if (!path) return
  await runImport(path, false)
} catch (error) {
  actionError.value = String(error)   // 取消也会走到这里
}
```

Wails 的文件选择器在用户取消时**抛出错误**（`cancelled by user`），而不是返回空路径；catch 把它当成失败展示。

## 2. 修法

### 2.1 统一识别「用户取消」

新增前端工具（如 `frontend/src/lib/wailsError.ts`）：

```ts
export function isDialogCancelled(error: unknown): boolean {
  const message = String((error as Error)?.message ?? error ?? '')
  return /cancelled by user|canceled by user|user cancel/i.test(message)
}
```

- 匹配大小写与 canceled/cancelled 两种拼写；
- 只在**对话框类**调用（文件选择、保存路径）里使用，其它错误照常显示。

### 2.2 导入路径

```ts
try {
  const path = await PluginService.SelectPluginArchive()
  if (!path) return
  await runImport(path, false)
} catch (error) {
  if (isDialogCancelled(error)) return   // 取消 = 无操作
  actionError.value = String(error)
}
```

- 取消后：不显示错误、不清空已有导入结果提示；
- 导出（新功能）的保存对话框同样处理。

### 2.3 其它对话框

同一模式复用到：导出路径选择、歌词/封面文件选择、保存目录选择等，凡是 Wails 文件对话框都要先判断取消。

## 3. 测试

**前端**

- `SelectPluginArchive` reject `cancelled by user` → 不设置 `actionError`；
- reject 其它错误 → 正常显示错误；
- 返回空字符串 → 视为取消；
- 导出保存对话框取消 → 同样无错误。

**人工**

1. 点「导入插件」→ 取消 → 页面无任何错误提示；
2. 导入非法包 → 仍显示具体错误；
3. 导出路径对话框取消 → 无错误。

## 4. 验收

- 自动：§3 全绿；
- 人工：§3 三条成立；
- 用户取消不再被当成错误。

## 5. 风险

- 错误文案依赖 Wails 版本，正则需容忍变体；若未来改为返回空值，逻辑仍兼容。
