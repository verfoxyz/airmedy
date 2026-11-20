# Bug：从云端下载的曲目丢封面（搜索页有缩略图，入库后无封面）

> 状态：✅ 已完成（2026-11-20）
> 完成内容：封面命中后异步回填（`domain.TrackCoverIndex` + `LibraryService.AttachCoverByIdentity`，由 `CatalogService` 的三条封面响应路径触发）；`tracks`/`albums` upsert 改为 `COALESCE`；promote 缺字节记 INFO；§3.4 启动后延迟 3s 的一次性回填（`CatalogService.BackfillCachedCovers`，5 个/秒，失败 WARN，成功广播 `library:track-updated`），补齐已入库、不会再请求云端封面的历史行。自动测试见 `internal/infra/sqlite/track_cover_repository_test.go`、`internal/app/catalog/cover_backfill_test.go`、`internal/app/library/cover_backfill_test.go`。
> 复现：搜索页 → 云端结果加入歌单 → 自动下载 → 曲目下载完成、文件本身无内嵌封面 → 库中该曲目/专辑无封面
> 关联：`download`/`merge`、`covercache`、`fix-dislike-covers.md`（同类封面问题）

---

## 1. 现场证据

- 文件：`Music/Airmedy/EVERLASTING - passengerprincess.flac`，`ffprobe` 无图片流；
- `tracks.artwork_key` 与 `albums.artwork_key` 均为空；
- `cover_cache_links` 中 **存在** `wy|3439390722` 的链接（说明封面在缓存里）；
- 日志：下载完成 → 合并（import 规则替换 remote 行）→ 无“cached cover”告警。

结论：promote 时 `ensurePromotedArtwork` 尝试从 cover cache 取字节，但当时取不到（链接未建立或被淘汰），函数静默返回；之后缓存里才有了这张图，但没有任何机制把它补到已入库的曲目上。

## 2. 根因

1. `ensurePromotedArtwork`：`BytesForIdentity` 返回空时直接 `return nil`，既不记录也不重试；
2. 封面缓存与本地曲目之间只有「promote 那一刻」的桥，缺少「缓存命中时回填」的机制；
3. `tracks` upsert 使用 `artwork_key = excluded.artwork_key`（`track_repository.go`），后续无内嵌封面的重扫会用空值**覆盖**已回填的 key；`albums` 同理。

## 3. 修法

### 3.1 缓存命中时回填（主修）

- 在 cover cache 的 `Get(...)`（以及 wails 封面服务里按 provider/externalID 返回图片的路径）命中后：
  - 查询是否存在 `provider + external_id` 匹配、且 `artwork_key` 为空的本地曲目；
  - 若存在，把缓存字节写入 artwork content cache 并 `CarryArtworkKey`（复用现有方法）；
- 一次命中只回填一次（幂等，`WHERE artwork_key IS NULL OR ''` 已保证）；
- 失败只记 WARN，不影响图片返回。

### 3.2 upsert 不覆盖已有封面

- `tracks` 冲突更新：`artwork_key = COALESCE(NULLIF(excluded.artwork_key,''), artwork_key)`；
- `albums` 同样处理；
- 语义：新扫描值优先，但**空值不清空**已有值；用户显式“移除封面”走单独接口。

### 3.3 可观测性

- `ensurePromotedArtwork` 取不到字节时记 INFO（`promote: cover not cached yet`），便于排查；
- 回填成功记 INFO（`cover: attached to local track`）。

### 3.4 启动回填（补齐历史行）

事件驱动回填只在「同一 provider+external_id 的云端封面再次被请求」时触发；已入库的行不会再请求云端封面，因此历史缺图行不会自动补上。

- 应用启动后（延迟 ~3s，避开首屏加载）后台执行一次回填：
  - 查询 `tracks.provider != '' AND tracks.external_id != '' AND (artwork_key IS NULL OR artwork_key = '')`；
  - 按 `(provider, external_id)` 去重，逐个调用 `BytesForIdentity` + `AttachCoverByIdentity`；
  - 全局限速（如每秒 5 个），失败只记 WARN，不重试；
  - 回填成功的行广播 `track.updated` / artwork 变更事件，让列表即时刷新。
- 只跑一次（同一进程内），不阻塞启动、不阻塞播放；
- 用户手动点「获取封面」时同样调用该路径（单行）。当前 UI 尚无该入口；单行走 `backfillOne`，与启动回填共用同一实现。

## 4. 测试

**Go**

- promote 时缓存无字节 → 不报错、行无封面；之后 `covercache.Get` 命中同 identity → 曲目获得 `artwork_key`，专辑同步；
- 重复命中不重复写；
- `artwork_key` 非空时不被空值 upsert 覆盖；
- 专辑 `artwork_key` 同理；
- 已存在封面时不回填、不覆盖。

**人工**

1. 复现原流程 → 下载完成后封面出现（不需要重新进页面）；
2. 重新扫描带内嵌封面的文件 → 封面保持；
3. 收藏/歌单列表封面正确。

## 5. 验收

- 自动：§4 全绿；
- 人工：§5 三条成立；
- 库里 115 条无封面曲目中，属于“云端下载且封面在缓存”的那部分能被自动补齐（可用一次性回填脚本或重启后自然回填验证）。

## 6. 风险

- 回填发生在封面请求路径，需保证不阻塞图片返回（异步 + 单次尝试）；
- `COALESCE` 会改变“清空封面”的语义，必须保留显式移除封面接口；
- 同一 identity 可能对应多条本地行（重复下载），回填时按 `artwork_key` 为空全部更新。
