# 任务：插件「导出」与导入图标修正

> 状态：✅ 已完成（导入/导出图标分开；导出模式只留行内「导出此插件」；新增 `ExportPlugin`/`SelectPluginExportPath`，zip 走 deflate 并排除日志/暂存/node_modules，运行中先停后重启；12 语言新增 5 个 key）
> 目的：设置 → 插件支持把已安装插件导出为压缩包；修正导入按钮图标方向
> 关联：`import-plugin.md`、`catalog/plugins`

---

## 1. 图标修正

- 现状：导入按钮用 `Upload`（箭头向上），看起来像导出；
- 改为：
  - **导入**：`FileDown`（箭头向下的文件）或 `Import`；
  - **导出**：`Upload`（或 `FileUp`），箭头向上表示把内容送出；
- 两个按钮并排：`[⇩ 导入插件]`、`[⇧ 导出插件]`，均为文字 + 图标。

## 2. 导出模式

点击顶部「导出插件」后进入**导出模式**：

| 元素 | 默认 | 导出模式 |
|---|---|---|
| 顶部「导入插件」 | 显示 | 隐藏 |
| 顶部「导出插件」 | 显示 | 变为「退出导出模式」 |
| 行内权限徽标（可存储数据 / 联网） | 显示 | **隐藏** |
| 行内状态（运行中 / 已停止） | 显示 | **隐藏** |
| 行内启用开关 | 显示 | **隐藏** |
| 行内右侧操作 | 设置/详情 | **「导出此插件」按钮** |

- 点击「导出此插件」→ 系统保存对话框（默认文件名 `<id>-<version>.zip`，过滤 `.zip`）；
- 保存成功 → 行内显示「已导出」短暂反馈；
- 取消对话框 → 无副作用；
- 再次点击顶部按钮退出导出模式，恢复原有行内容。

## 3. 打包内容

- 打包 `plugins/<id>/` 目录内全部文件：`airmedy-plugin.json`、`wrapper.js`、`sources/`、`src/`、运行时资源等；
- **不包含**：日志、临时文件（`.import-*`）、`node_modules`（如果存在，保持与安装包一致，不打包依赖）；
- **不包含**数据库里的插件设置（token 等凭据只存在 DB/keyring，不在目录内）；
- 打包前若插件正在运行：先停止 → 打包 → 按原状态重新启动，保证文件一致；
- 输出为标准 zip（deflate），保留相对路径。

## 4. 后端

- 新增 `ExportPlugin(id, destPath) error`：
  - 校验 id 存在、路径合法（只允许导出 `plugins/<id>` 下内容）；
  - 创建 zip（`archive/zip`），写入时保留文件权限无关（Windows）；
  - 已存在目标文件时由前端确认覆盖（后端允许覆盖或在参数里带 overwrite）；
- Wails：`SelectPluginExportPath(defaultName) (string, error)` + `ExportPlugin(id, path)`；
- 错误：目录不存在、磁盘写入失败、插件运行中且无法停止 → 返回明确消息。

## 5. 前端

- `PluginsSettings.vue`：新增 `exportMode` 状态与按钮；
- `PluginRow.vue`：新增 prop `exportMode` 与 emit `export`；
- 导出中：按钮显示旋转/禁用，成功短暂显示对勾；
- 12 语言新增：`settings.plugins.export`、`settings.plugins.export_this`、`settings.plugins.export_done`、`settings.plugins.exit_export`、`settings.plugins.export_failed`。

## 6. 测试

**Go**

- 导出 zip 包含 manifest 与 sources；
- 不存在的 id → 错误；
- 目标路径已存在且 `overwrite=false` → 返回冲突；
- 运行中的插件：停止→导出→恢复运行；
- 导出目录外的路径不会被写入。

**前端**

- 进入/退出导出模式时元素显隐正确；
- 导出模式下行内只有「导出此插件」；
- 取消保存对话框无变化；
- 导入/导出图标方向正确（快照或 icon 组件断言）。

**人工**

1. 导入按钮图标为向下箭头，导出为向上；
2. 进入导出模式 → 徽标/状态/开关消失，出现「导出此插件」；
3. 导出的 zip 能重新导入并正常启用；
4. 取消保存无副作用。

## 7. 验收

- 自动：§6 全绿；
- 人工：§7 四条成立；
- 导出的包与安装目录内容一致（除运行期文件）。

## 8. 风险

- 插件运行中写入 `sources/` 可能导致包不一致，必须先停止；
- 导出包可能含插件作者的脚本，体积可能较大（zip 压缩后可控）；
- 若插件目录缺失（用户手动删除），导出返回明确错误而不是空包。
