# Database

<!-- toc -->
- [Summary](#summary)
- [Files](#files)
- [Connection Setup](#connection-setup)
- [Migration History](#migration-history)
- [Full Schema](#full-schema)
  - [Core Entity Tables](#core-entity-tables)
  - [Junction Tables (Many-to-Many)](#junction-tables-many-to-many)
  - [State Tables (Single-Row)](#state-tables-single-row)
  - [Listening Insights Tables](#listening-insights-tables)
  - [EQ Tables](#eq-tables)
  - [Indexes](#indexes)
- [Repository Patterns](#repository-patterns)
  - [TrackRepository — Key Queries](#trackrepository-key-queries)
  - [AlbumRepository — Key Queries](#albumrepository-key-queries)
  - [PlaylistRepository — Track Ordering (LexoRank)](#playlistrepository-track-ordering-lexorank)
- [ID Generation](#id-generation)
<!-- /toc -->

## Summary

SQLite database managed via `golang-migrate` for schema versioning and `sqlx` for query execution. The schema uses a normalized relational model with many-to-many junction tables for artist/genre/composer relationships.

## Files

| File                                    | Purpose                      |
| --------------------------------------- | ---------------------------- |
| `internal/infra/sqlite/sqlite.go`       | Connection, migration runner |
| `internal/infra/sqlite/migrations/`     | SQL up/down migration files  |
| `internal/infra/sqlite/columns.go`      | Shared SQL column selections |
| `internal/infra/sqlite/*_repository.go` | Repository implementations   |
| `internal/infra/sqlite/listening_repository.go` | Listening session persistence and analytics aggregates |

## Connection Setup

- Driver: `github.com/mattn/go-sqlite3` (cgo)
- Query builder: `github.com/jmoiron/sqlx`
- Migrations: `github.com/golang-migrate/migrate/v4`
- Write serialization: single write connection with WAL mode enabled.
- Migrations run automatically on startup before any service initializes.

## Migration History

| #      | File                           | Change                                                                                                                             |
| ------ | ------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------- |
| 000001 | `init_schema.up.sql`           | Full initial schema (tracks, albums, artists, genres, composers, playlists, lyrics, watched_folders, all junction tables, indexes) |
| 000002 | `eq_profiles.up.sql`           | Add `eq_profiles` and `eq_bands` tables                                                                                            |
| 000003 | `favorites.up.sql`             | `ALTER TABLE tracks ADD COLUMN is_favorite INTEGER DEFAULT 0`, add index                                                           |
| 000004 | `player_state.up.sql`          | Add `player_state` table (single-row, CHECK id = 1)                                                                                |
| 000005 | `app_settings.up.sql`          | Add `app_settings` table (single-row)                                                                                              |
| 000006 | `app_settings_theme.up.sql`    | `ALTER TABLE app_settings ADD COLUMN theme TEXT DEFAULT 'system'`                                                                  |
| 000007 | `playlist_artwork.up.sql`      | `ALTER TABLE playlists ADD COLUMN artwork_key TEXT`                                                                                |
| 000008 | `extra_track_metadata.up.sql`  | Add `bpm`, `label`, `isrc`, `play_count` to `tracks`                                                                               |
| 000009 | `eq_profile_is_default.up.sql` | Add `is_default` to `eq_profiles`, set all existing = 1                                                                            |
| 000010 | `app_settings_lastfm.up.sql`   | `ALTER TABLE app_settings ADD COLUMN lastfm_username TEXT`                                                                         |
| 000011 | `app_settings_updates.up.sql`  | Add `auto_check_update`, `start_at_login` to `app_settings`                                                                       |
| 000012 | `playlist_lexorank.up.sql`     | Convert `playlist_tracks.position` from INTEGER to TEXT (LexoRank string), migrate existing data with computed ranks              |
| 000013 | `app_settings_eq.up.sql`       | `ALTER TABLE app_settings ADD COLUMN eq_enabled BOOLEAN DEFAULT 0`                                                                |
| 000014 | `meta_lyrics.up.sql`                 | Add `meta_content` and `meta_source` to `lyrics` table; add `lrclib_mode` to `app_settings`; backfill lyrics from `other_metadata` |
| 000015 | `artist_artwork.up.sql`              | `ALTER TABLE artists ADD COLUMN artwork_key TEXT`                                                                                    |
| 000016 | `app_settings_artist_artwork.up.sql` | `ALTER TABLE app_settings ADD COLUMN use_online_artist_artwork BOOLEAN NOT NULL DEFAULT 1`                                          |
| 000017 | `lyrics_provider_settings.up.sql`    | Add `enable_lrclib`, `enable_kugou`, `prefer_metadata_lyrics` (all `BOOLEAN NOT NULL DEFAULT 1`) to `app_settings`                 |
| 000018 | `app_settings_tray.up.sql`           | `ALTER TABLE app_settings ADD COLUMN show_tray_icon BOOLEAN NOT NULL DEFAULT 1`                                                    |
| 000019 | `app_settings_prevent_sleep.up.sql`  | `ALTER TABLE app_settings ADD COLUMN prevent_sleep_while_playing BOOLEAN NOT NULL DEFAULT 0`                                       |
| 000020 | `remote_server.up.sql`               | Add `remote_server_enabled` (0), `remote_server_port` (0), `remote_server_password` (`''`) to `app_settings`                       |
| 000021 | `show_player_indicator.up.sql`       | `ALTER TABLE app_settings ADD COLUMN show_player_indicator BOOLEAN NOT NULL DEFAULT FALSE` (down is a no-op — column kept)         |
| 000022 | `prefer_local_lyrics.up.sql`         | `ALTER TABLE app_settings RENAME COLUMN prefer_metadata_lyrics TO prefer_local_lyrics` (value preserved)                           |
| 000023 | `artist_artwork_source.up.sql`       | `ALTER TABLE artists ADD COLUMN artwork_source TEXT NOT NULL DEFAULT ''` — tracks artwork origin (`online`/`local_file`/`manual`)   |
| 000024 | `app_settings_artist_artwork.up.sql` | Add `prefer_local_artist_artwork BOOLEAN NOT NULL DEFAULT 1` and `last_scan_version TEXT NOT NULL DEFAULT ''` to `app_settings`     |
| 000026 | `drop_prefer_local_artist_artwork.up.sql` | Drop `prefer_local_artist_artwork` — replaced by deriving from `use_online_artist_artwork` |
| 000025 | `artist_artwork_multi_source.up.sql` | Replace `artwork_key`/`artwork_source` with per-source `artwork_key_manual`/`_local`/`_online` (backfilled), then drop the old two |
| 000027 | `lyrics_folder.up.sql`               | Add `lyrics_folder_enabled`, `lyrics_folder_path`, `lyrics_subfolder_enabled`, `lyrics_subfolder_name` to `app_settings` (dedicated folder + per-track subfolder lyrics lookup) |
| 000028 | `prefer_local_artist_artwork.up.sql` | Re-add `prefer_local_artist_artwork BOOLEAN NOT NULL DEFAULT 1` — nested sub-toggle: when online artwork is on, a local/manual image suppresses the Deezer one |
| 000029 | `mini_player_state.up.sql`           | Add `mini_player_state` table (single-row, CHECK id = 1) — persists mini player window geometry (`x`, `y`, `width`, `height`), `always_on_top`, and `has_position` |
| 000030 | `tag_delimiters.up.sql`              | Add `artist_delimiters`, `album_artist_delimiters`, `genre_delimiters`, `composer_delimiters` to `app_settings` (TEXT, JSON arrays, default `'[";","\\",","]'`) — user-configurable multi-value tag splitting |
| 000031 | `library_sync_state.up.sql`          | Add `library_sync_state` table (single-row, CHECK id = 1) with `delimiters_signature TEXT` — records the delimiter config the library data currently reflects, so a sync knows whether to re-split |
| 000032 | `add_comma_default_delimiter.up.sql` | Add `,` to the default delimiter set: `UPDATE app_settings SET <col> = '[";","\\",","]' WHERE <col> = '[";","\\"]'` (only rows still on the previous default; user-customized lists untouched) |
| 000033 | `update_default_delimiters.up.sql`   | Update default delimiters: change single backslash `\` to double backslash `\\` (JSON `'[";","\\\\",","]'`) for rows still on the previous default |
| 000034 | `track_features.up.sql`              | Add `track_features` table (one-time DSP analysis: loudness/dynamics/spectral + reserved-null mood cols); add `tracks.analyzed_version INTEGER NOT NULL DEFAULT 0` (0 = pending) + `idx_tracks_analyzed_version`; add `normalization_enabled`, `normalization_mode` ('off'), `normalization_target_lufs` (-14), `normalization_prevent_clip` (1) to `app_settings` |
| 000035 | `junction_reverse_indexes.up.sql`    | Add reverse-lookup indexes on junction tables (`idx_track_artists_artist_id`, `idx_track_album_artists_artist_id`, `idx_track_genres_genre_id`, `idx_track_composers_composer_id`, `idx_album_artists_artist_id`) — speeds orphan-cleanup anti-joins and `GetBy{Artist,Genre,Composer}ID` |
| 000036 | `onset_variance.up.sql`              | `ALTER TABLE track_features ADD COLUMN onset_variance REAL` (danceability input; down keeps column — SQLite `DROP COLUMN` unsafe across versions) |
| 000037 | `corpus_feature_stats.up.sql`        | Add `feature_percentiles` table (per-feature `p1/p5/p50/p95/p99` + `sample_count`/`computed_at`, corpus normalization stats for mood derivation); add `app_settings.mood_derivation_version INTEGER NOT NULL DEFAULT 0` |
| 000038 | `track_mood_version.up.sql`          | `ALTER TABLE tracks ADD COLUMN mood_derived_version INTEGER NOT NULL DEFAULT 0` + `idx_tracks_mood_derived_version` — marks a track's mood stale vs `app_settings.mood_derivation_version` for re-derivation |
| 000054 | `track_brightness.up.sql`            | Add corpus-normalized `track_features.brightness`, derived from spectral centroid for Mood Radio similarity; invalidate cached mood values for backfill |
| 000055 | `track_brightness_index.up.sql`      | Add `idx_track_features_brightness` for live Smart Playlist brightness ranges |
| 000039 | `track_bitdepth_codec.up.sql`        | `ALTER TABLE tracks ADD COLUMN bit_depth INTEGER NOT NULL DEFAULT 0`, `ADD COLUMN codec TEXT NOT NULL DEFAULT ''` — bits-per-sample and inner codec (e.g. m4a `aac`/`alac`) from the `go-taglib` fork, used to classify Lossy/Lossless/Hi-Res/DSD |
| 000040 | `metadata_schema_version.up.sql`     | `ALTER TABLE library_sync_state ADD COLUMN metadata_schema_version INTEGER NOT NULL DEFAULT 0` — tracks which extractor field-set a library's data reflects, so a sync can force one full re-parse when it's behind (see `catalog/library`) |
| 000047 | `library_analysis_worker_count.up.sql` | `ALTER TABLE app_settings ADD COLUMN library_analysis_worker_count INTEGER NOT NULL DEFAULT 2` — persists the desired concurrent worker count for the library-analysis pool; down intentionally keeps the column |
| 000048 | `crossfade_seconds.up.sql`              | `ALTER TABLE app_settings ADD COLUMN crossfade_seconds INTEGER NOT NULL DEFAULT 0` — track-transition overlap in seconds, 0 = off/gapless (see `catalog/player`) |
| 000049 | `blend_artwork_during_crossfade.up.sql` | `ALTER TABLE app_settings ADD COLUMN blend_artwork_during_crossfade BOOLEAN NOT NULL DEFAULT 1` — fullscreen artwork blend during automatic crossfade |
| 000050 | `high_contrast_lyrics.up.sql` | `ALTER TABLE app_settings ADD COLUMN high_contrast_lyrics BOOLEAN NOT NULL DEFAULT 1` — fullscreen lyrics glass panel; false uses the immersive panel |
| 000051 | `analysis_component_versions.up.sql` | Add `track_analysis_components` for independently versioned `ffmpeg`/`aubio` raw analysis; backfill only legacy tracks with `analyzed_version >= 4` (missing feature row becomes `failed`) |
| 000052 | `track_analysis_pending_mask.up.sql` | Add indexed `tracks.analysis_pending_mask` (FFmpeg=1, aubio=2), backfilled from component versions; makes progress/backfill proportional to unresolved tracks |
| 000053 | `pending_analysis_backfill_order.up.sql` | Add partial `(created_at, id)` index for stable pending-analysis backfill without a temp sort |
| 000056 | `eq_profile_preamp_gain.up.sql` | Add legacy per-profile `preamp_gain` to `eq_profiles` |
| 000057 | `app_settings_stereo_width.up.sql` | Add global `stereo_width` (default 100) to `app_settings` |
| 000058 | `global_eq_preamp.up.sql` | Move the active profile's legacy preamp to global `app_settings.eq_preamp`, then remove `eq_profiles.preamp_gain` |
| 000059 | `eq_preset_key.up.sql` | Add unique non-empty `eq_profiles.preset_key` for stable built-in preset identity |
| 000060 | `app_settings_auto_advance_notifications.up.sql` | Add `app_settings.auto_advance_notifications_enabled BOOLEAN NOT NULL DEFAULT TRUE` for the macOS automatic-track notification preference |
| 000062 | `listening_insights.up.sql` | Add append-only `listening_sessions` plus per-track/day aggregate `daily_track_listening_stats`, with date indexes, for listening insights |
| 000063 | `playback_attempts.up.sql` | Add raw playback attempts plus daily completion/skip/stop aggregates for completion and skip rates |
| 000064 | `playback_attempt_listening_time.up.sql` | Add aggregate listened seconds to calculate average playback session length |
| 000065 | `mobile_pairing.up.sql` | Add desktop pairing identity and trusted mobile public-key tables |
| 000067 | `mobile_library_sync.up.sql` | Add persisted per-device library-sync plans and idempotent asset receipts |
| 000068 | `mobile_sync_lyric_cache.up.sql` | Add desktop cache of effective lyric snapshots, output versions, and input fingerprints used while creating mobile-sync plans |
| 000069 | `mobile_playlist_sync.up.sql` | Add durable per-device playlist-mutation ledger used to deduplicate mobile reconciliation retries |
| 000070 | `mobile_playlist_reconciliation.up.sql` | Add global playlist LWW/tombstone watermarks and device/reconciliation-owned artwork staging with expiry index |
| 000071 | `mobile_favorite_sync.up.sql` | Add trusted-device favorite mutation ledger and per-track last-write-wins favorite watermark for mobile reconciliation |
| 000072 | `listening_sources.up.sql` | Add source-device identity to raw listening rows and daily aggregate keys for cross-device sync |
| 000073 | `living_artwork_background.up.sql` | Add `app_settings.living_artwork_background BOOLEAN NOT NULL DEFAULT 1` |
| 000074 | `romanization_enabled.up.sql` | Add `app_settings.romanization_enabled BOOLEAN NOT NULL DEFAULT 1` |
| 000075 | `lyrics_glow.up.sql` | Add `app_settings.lyrics_glow BOOLEAN NOT NULL DEFAULT 0` |
| 000076 | `show_player_favorite_button.up.sql` | Add `app_settings.show_player_favorite_button BOOLEAN NOT NULL DEFAULT 0`; down removes the column |
| 000077 | `remote_tracks.up.sql` | Add `tracks.availability/provider/external_id` plus a partial unique index on `(provider, external_id)` for rows with an external id. `path` stays NOT NULL UNIQUE: an online track that has no file yet carries the virtual `remote://<provider>/<external_id>` path, so `domain.RemotePath` is the only writer and the unique index deduplicates per source without rebuilding the table |
| 000078 | `download_jobs.up.sql` | Add `download_jobs`, the queue for remote tracks. A partial unique index on `track_id` covers only `queued`/`active`, so a second enqueue is rejected at the DB level; retries UPDATE the same row (`attempts + 1`, back to `queued`). `playlist_id` is nullable with `ON DELETE SET NULL` so removing a playlist never aborts a download |
| 000079 | `download_settings.up.sql` | Add `app_settings.download_dir/download_quality/auto_download_on_playlist_add`; an empty `download_dir` means "resolve the default at read time" |
| 000080 | `plugin_settings.up.sql` | Add `plugin_settings(plugin_id, enabled, updated_at)`, the per-plugin enable flag. A missing row means *disabled*: enabling a plugin launches a third-party process, so the default has to be off. One row per plugin — a plugin is one functional unit with no parent row to defer to, so the schema needs no hierarchy. Down drops the table |
| 000081 | `lx_sources.up.sql` | Add `lx_sources(id, name, file_path, enabled, position, created_at, updated_at)` plus an index on `position`, the imported lx custom-source list. The lx plugin runs the scripts; the core owns the list because the plugin is a child process with no persistence and the user manages it from settings. `position` is the try order (`0..n-1`, rewritten transactionally by reorder) so a concurrent read never sees two rows at the same priority. Down drops the table |
| 000085 | `download_naming_order.up.sql` | Add `app_settings.download_naming_order TEXT NOT NULL DEFAULT 'title-artist'`. Values are `title-artist` / `artist-title`; the repository falls back to the default on read, and the settings service rejects any other value on save. Only affects files finalized after the change |
| 000084 | `repair_remote_ready_rows.up.sql` | Repairs rows a finished download left unplayable: a leftover `remote://` row marked `ready` while another row held the file. Moves the user's favorite/play count/playlist entries onto the row that owns the file, deletes the leftover, then gives the survivor the identity (steps in that order — `idx_tracks_provider_external` is UNIQUE). Rows whose target file is no longer in the library are left alone. Down is a deliberate no-op: the split cannot be reconstructed. |
| 000083 | `download_content.up.sql` | Add `app_settings.download_with_lyrics/download_with_lyric_translation/download_with_cover`, the three download-content switches. Each is an independent network request, so the defaults matter: lyrics and translation off, cover on. The translation/lyrics contradiction is collapsed in `domain.ResolveDownloadContent`, not in SQL. Down drops the three columns |
| 000082 | `plugin_kv.up.sql` | Add `plugin_kv(plugin_id, key, value, updated_at)` with a composite primary key on `(plugin_id, key)`, the only persistence a plugin has (`storage.*`). `value` is opaque TEXT: the plugin's own JSON, never parsed by the host. Limits (64 KiB per value, 128-byte keys, 256 keys per plugin) are enforced in `app/pluginkv` rather than by CHECK constraints, so raising one needs no migration. Down drops the table |
| 000086 | `download_jobs_keep_history.up.sql` | Rebuild `download_jobs` to drop the `track_id → tracks(id) ON DELETE CASCADE` FK. Deleting a track (or folding a remote row into the imported one) must not erase its download history; `DeleteByTrack` removes jobs explicitly when the user deletes a file. `playlist_id` keeps `ON DELETE SET NULL`, and the two indexes are recreated. Down restores the FK and copies only rows whose track still exists |
| 000087 | `track_raw_album_name.up.sql` | Add `tracks.raw_album_name TEXT NOT NULL DEFAULT ''`. A remote row has no album entity, so this is the only place the search result's album name can live until the downloaded file is tagged with it. Down drops the column |
| 000088 | `lyric_translation.up.sql` | Add `lyrics.translation_content/translation_source` so a provider's `tlyric` is stored apart from the original instead of concatenated, and `mobile_sync_lyric_cache` keeps the translation in the cached snapshot. Add `app_settings.lyrics_secondary_mode TEXT NOT NULL DEFAULT 'translation'`; existing rows map `romanization_enabled=true → romanization`, `false → none`. The post-migration backfill in `NewDB` splits legacy `原文 ^ 翻译` rows once. Down drops every added column |
| 000089 | `cover_cache.up.sql` | Add `cover_cache(url_hash, path, bytes, mime, last_used)` plus `idx_cover_cache_last_used`, the index for the persistent remote-cover cache (`internal/infra/covercache`). `url_hash` is the remote URL's sha256 so the same image is downloaded once; `path` is a flat file name relative to `<DataDir>/cover-cache/`; `bytes` is recorded at write time so eviction can SUM without stat-ing files; `last_used` is the LRU key updated on every hit. Down drops the index and table |
| 000090 | `stream_cache_settings.up.sql` | Add `app_settings.stream_cache_mb INTEGER NOT NULL DEFAULT 2048` and `stream_quality TEXT NOT NULL DEFAULT '320k'`, the stream-playback cache limit and the quality passed to `stream.resolve`. The repository clamps the size to `[256, 20480]` MB (`domain.ClampStreamCacheMB`; 0 means "unset" and becomes 2048) and quality through `domain.ResolveDownloadQuality`. Down drops both columns |
| 000091 | `stream_cache.up.sql` | Add `stream_cache(cache_key, provider, external_id, title, title_key, artist, artist_key, artists, album, duration_ms, quality, audio_path, total_bytes, received_bytes, complete, playback_progress, pending_promote, created_at, last_used)` plus identity/match/LRU indexes. The audio body stays at `<DataDir>/stream-cache/<cache_key>.audio`; this row is the only metadata, replacing the `<key>.json` sidecar. `cache_key` is `sha256(provider + "/" + external_id)`; `title_key` is a `domain.NormalizationKey` value and `artist_key` a `domain.ArtistSetKey` value (order and separator independent) used for strict cross-source matching, with `duration_ms` compared only when both sides are non-zero. Timestamps are Unix seconds. Down drops the indexes and table |
| 000092 | `cover_cache_identity.up.sql` | Add `cover_cache.provider/external_id/pinned` plus `idx_cover_cache_identity`. The identity is written by `GetCatalogCovers` so a cover can be pinned while its audio is in `stream_cache`; eviction orders by `pinned ASC, last_used ASC`, so unpinned covers go first and a pinned one survives until every unpinned row is gone. Existing rows get an empty identity and `pinned = 0` (pure LRU) and are filled in on the next hit for the same URL. Down drops the index and columns |
| 000093 | `cover_cache_url.up.sql` | Add `cover_cache.url TEXT NOT NULL DEFAULT ''`, the remote URL a cover came from. A row keyed only by `url_hash` can serve the file but cannot re-fetch an evicted image, and promotion into the library needs the URL (or the cached bytes) to embed artwork. Existing rows keep an empty URL, filled in on the next hit for the same hash. Down drops the column |
| 000094 | `stream_cache_promoted.up.sql` | Add `stream_cache.promoted INTEGER NOT NULL DEFAULT 0`. Promotion **moves** the cache file, so the row outlives its audio; `promoted=1` tells the worker the entry must never be completed again. **Retired by 000105**. Down drops the column |
| 000095 | `promotion_tasks.up.sql` | Add `promotion_tasks(id, track_id, provider, external_id, title, artist, state, quality, error, created_at, started_at, finished_at)` plus `(state, created_at)` and `(provider, external_id)` indexes. One row per promotion request; title/artist are request-time snapshots. **Retired by 000104**, which mirrors queued/running rows into `media_requests` before dropping it. Down drops the indexes and table |
| 000096 | `stream_cache_discard_pending.up.sql` | Add `stream_cache.discard_pending INTEGER NOT NULL DEFAULT 0`, the independent "this cache is no longer needed" flag. **Retired by 000105**; a deferred discard is now remembered in memory by the cache and runs on session close. Down drops the column |
| 000097 | `cover_cache_links.up.sql` | Add `cover_cache_links(url_hash, provider, external_id, created_at)` plus identity and hash indexes, and backfill it from the non-empty single-value `cover_cache.provider/external_id` columns. One album cover is shared by several tracks, so identity is many-to-many: `AssetForIdentity`/`RemoteForIdentity`/`BytesForIdentity` join links, and every `Get` inserts a link for the identity that resolved to the URL. `pinned` stays on `cover_cache` (any linked identity pins the URL). Down drops the indexes and table; the legacy columns stay for rollback |
| 000098 | `lastfm_pending_scrobbles.up.sql` | Add `lastfm_pending_scrobbles(id, artist, title, album, album_artist, track_number, duration, started_at, attempts, last_error, next_retry_at, created_at)` plus `idx_lastfm_pending_retry`. A qualified play is written before the network request; `UNIQUE(artist, title, started_at)` makes one play enqueue once. `started_at` is the Last.fm scrobble timestamp (Unix seconds); `next_retry_at` is the next allowed attempt (`NULL` = permanently refused/ignored). The worker reads due rows oldest-first, batches at most fifty, and cleanup enforces the 30-day/20-attempt/5000-row limits. Down drops the index and table |
| 000099 | `artist_aliases.up.sql` | Add `artist_aliases(alias_key, canonical_key, evidence, enabled, created_at)` with `(alias_key, canonical_key)` as the PK and `idx_artist_aliases_canonical`. One row stores one direction of an unordered pair; expansion reads both directions. `evidence` is `merge` (learned from a successful merge) or `manual` (settings). `enabled=0` keeps the row but removes it from matching, so a learned mistake is not re-learned. Only normalized single-artist keys are stored; `ArtistAliasRepository.ExpandArtists` expands one hop. Down drops the index and table |
| 000100 | `lastfm_recommendation_lists.up.sql` | Add `lastfm_recommendation_lists(kind, title, payload, updated_at)` and `lastfm_recommendation_items(kind, position, match_key, title, artist, artists, album, duration, cover_url, cover_url_large, downloadable, blocked_reason, sources, matching, matched, no_source, provider, external_id, state, local_track_id)` with `(kind, match_key)` as the PK and `idx_lastfm_recommendation_matching`. `kind` is `top_tracks` / `similar`; `position` preserves Last.fm order; `artists` and `sources` are JSON. Saving a list replaces its rows in one transaction; match progress updates rows in place. `matching=1` is the restart queue the worker drains. Down drops the index and tables |
| 000101 | `lastfm_suspicious_matches.up.sql` | Add `lastfm_recommendation_items.suspicious INTEGER NOT NULL DEFAULT 0`. A local match is accepted when title + artist set agree even if the duration disagrees by more than `domain.LocalMatchSuspiciousSeconds` (10s); the flag persists with the row so the UI keeps showing "questionable track" after a restart. Down drops the column |
| 000102 | `stream_cache_tasks.up.sql` | Add `stream_cache_tasks(id, provider, external_id, title, artist, quality, state, bytes_total, bytes_done, error, started_at, finished_at)` plus `(state, started_at DESC)` and `(provider, external_id)` indexes. One row per **actual** stream-cache download session (a cache hit writes none); `active` is closed as `done`/`failed`, shutdown and crash recovery mark leftovers failed with `interrupted`, and only finished rows are trimmed/cleared. Down drops the table |
| 000103 | `media_requests.up.sql` | Add `media_requests(id, provider, external_id, track_id, desired, quality, state, phase, attempts, last_error, next_attempt_at, created_at, updated_at, finished_at)` with `UNIQUE(provider, external_id)` and `(state, next_attempt_at)`, plus append-only `media_request_events(id, request_id, state, phase, detail, created_at)` and its request index. The unique key is the idempotency boundary: every save entry point upserts one request, and download/promotion work becomes its execution detail. Down drops the event index and both tables |
| 000104 | `drop_promotion_tasks.up.sql` | Mirror queued/running `promotion_tasks` and active `download_jobs` (joined to their track's identity) into `media_requests` with `INSERT OR IGNORE`, then drop `promotion_tasks`. Down recreates the empty table and indexes; the mirrored requests stay |
| 000105 | `drop_stream_cache_flags.up.sql` | Mirror `stream_cache` rows with `pending_promote=1` into `media_requests`, then drop `pending_promote`, `promoted` and `discard_pending`. Down re-adds the three columns with `DEFAULT 0`; the requests already mirrored are kept |
| 000106 | `lastfm_weekly_discover.up.sql` | Add `lastfm_recommendation_items.play_count`, `week_from`, `week_to` and the same `week_from` / `week_to` to `lastfm_recommendation_lists` (all `INTEGER NOT NULL DEFAULT 0`). Weekly rows keep Last.fm's playcount and the chart window, and the list header keeps the window for an empty week; `kind` becomes `weekly_echo:<from>` per week, plus `discover`. The list header's `payload` now holds the discover candidate pool. Down deletes the discover/weekly lists and their rows before dropping the columns |
| 000107 | `media_request_snapshot.up.sql` | Add `media_requests.title` and `media_requests.artist` (`TEXT NOT NULL DEFAULT ''`), filled from the saved row when the request is first created. A promotion merge can delete that row; the snapshot keeps the tasks page's label readable and its `request_id` is the stable row key. Existing rows keep empty values and fall back to a track lookup / external id. Down drops both columns |
| 000109 | `lastfm_match_cache.up.sql` | Add `lastfm_match_cache(match_key PK, provider, external_id, local_track_id, no_source, suspicious, cover_url, duration, updated_at, expires_at)` plus `idx_lastfm_match_cache_expiry`. One row per normalised artist+title, shared by every recommendation list and surviving restarts. Reads ignore expired rows; a write upserts, deletes expired rows and trims to the newest 5000. TTL is per outcome: provider 14 days, local hit 30 days, `no_source` 3 days, suspicious 7 days. Down drops the index and table |
| 000110 | `dislikes.up.sql` | Add `dislikes(id PK, kind, match_key, title, artist, created_at)` with `UNIQUE (kind, match_key)` and `idx_dislikes_kind`. `kind` is `track` / `artist`; `match_key` is the same identity the match cache uses (normalised artist+title, or `ArtistSetKey` for an artist). A dislike is local-only: it hides the identity from Discover and Last.fm radio and is idempotent on repeat. Down drops the index and table |
| 000111 | `catalog_source_order.up.sql` | Add `app_settings.catalog_source_order TEXT NOT NULL DEFAULT '[]'`, a JSON array of normalized provider ids. The order decides cross-source tie-breaks, the fan-out order and the source chips; it never changes a source's own ranking. Reads drop unknown providers and append newly available ones alphabetically, so `[]` is the historical alphabetical default. The dedicated writer only touches this column, so a settings-page save cannot erase it. Down drops the column |
| 000112 | `catalog_disabled_sources.up.sql` | Add `app_settings.catalog_disabled_sources TEXT NOT NULL DEFAULT '[]'`, a JSON array of normalized provider ids the user switched off. It is a negative list: a new source is enabled by default. Disabled sources keep their position in `catalog_source_order`, so re-enabling restores it; the two columns are written by separate methods and cannot overwrite each other. Down drops the column |
| 000113 | `dislike_purge_files.up.sql` | Add `app_settings.dislike_purge_files BOOLEAN NOT NULL DEFAULT 0`. When on, a dislike also deletes the song's (or artist's) local audio, unreferenced artwork, stream cache and saved lyrics through the normal delete path; off keeps the mark a pure recommendation filter. Down drops the column |

`listeningRepository.GetListeningInsights` returns up to 50 entries for both Top Artists
(ordered by listened seconds) and Top Tracks (ordered by play count, then listened
seconds, then title for a stable tie-break).

## Full Schema

### Core Entity Tables

```sql
artists (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    sort_name TEXT NOT NULL,
    normalization_key TEXT,
    artwork_key_manual TEXT,  -- user-set image (highest priority)
    artwork_key_local TEXT,   -- scanned artist.jpg/png
    artwork_key_online TEXT,  -- Deezer fetch
    created_at DATETIME,
    updated_at DATETIME
)

albums (
    id TEXT PRIMARY KEY,
    title TEXT NOT NULL,
    sort_title TEXT NOT NULL,
    normalization_key TEXT,
    year INTEGER,
    copyright TEXT,
    artwork_key TEXT,
    created_at DATETIME,
    updated_at DATETIME
)

genres (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    normalization_key TEXT
)

composers (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    normalization_key TEXT
)

tracks (
    id TEXT PRIMARY KEY,
    path TEXT NOT NULL UNIQUE,
    title TEXT NOT NULL,
    sort_title TEXT NOT NULL,
    album_id TEXT REFERENCES albums(id) ON DELETE SET NULL,
    year INTEGER,
    track_number INTEGER,
    total_tracks INTEGER,
    disc_number INTEGER,
    total_discs INTEGER,
    duration INTEGER,           -- seconds
    bitrate INTEGER,
    sample_rate INTEGER,
    format TEXT,
    bit_depth INTEGER NOT NULL DEFAULT 0,  -- 0 = unknown/legacy row, not yet re-synced (000039)
    codec TEXT NOT NULL DEFAULT '',        -- inner codec for container formats, e.g. m4a aac/alac (000039)
    artwork_key TEXT,
    raw_artist_names TEXT,
    raw_album_artist_names TEXT,
    raw_album_name TEXT NOT NULL DEFAULT '',  -- album name from the online search result (000087)
    raw_genre_names TEXT,
    raw_composer_names TEXT,
    copyright TEXT,
    other_metadata TEXT,        -- JSON blob of all raw tags
    file_size INTEGER DEFAULT 0,
    bpm INTEGER,
    label TEXT,
    isrc TEXT,
    play_count INTEGER DEFAULT 0,
    is_favorite INTEGER DEFAULT 0,
    analyzed_version INTEGER NOT NULL DEFAULT 0,  -- 0 = pending DSP analysis (000034)
    analysis_pending_mask INTEGER NOT NULL DEFAULT 3, -- FFmpeg=1, aubio=2; indexed unresolved work (000052)
    mood_derived_version INTEGER NOT NULL DEFAULT 0,  -- stale vs app_settings.mood_derivation_version → re-derive (000038)
    availability TEXT NOT NULL DEFAULT 'ready',       -- ready | remote | downloading | failed (000077); non-ready rows carry a remote:// path
    provider TEXT NOT NULL DEFAULT '',                -- '' = local file; otherwise the source id, e.g. wy (000077)
    external_id TEXT NOT NULL DEFAULT '',             -- provider-side track id; unique per (provider, external_id) (000077)
    mtime DATETIME,
    created_at DATETIME,
    updated_at DATETIME
)

track_features (   -- one-time DSP analysis (000034); 0 rows until analyzer runs
    track_id TEXT PRIMARY KEY REFERENCES tracks(id) ON DELETE CASCADE,
    analyzer_version INTEGER NOT NULL DEFAULT 0,
    analyzed_at DATETIME,
    loudness_lufs REAL, loudness_range REAL, true_peak REAL, rms REAL, crest REAL,        -- ebur128 + astats
    spectral_centroid REAL, spectral_rolloff REAL, spectral_flatness REAL,
    spectral_flux REAL, zcr REAL,                                                          -- aspectralstats
    onset_variance REAL,                                                                   -- aubio onset spread; danceability input (000036)
    tempo REAL,                                                                             -- aubio tempo
    energy REAL, danceability REAL, brightness REAL                                         -- derived from raw features vs feature_percentiles; brightness is normalized spectral centroid
)

track_analysis_components (   -- independent raw-source freshness (000051)
    track_id TEXT REFERENCES tracks(id) ON DELETE CASCADE,
    component TEXT,           -- ffmpeg | aubio
    version INTEGER,
    status TEXT,              -- complete | failed
    analyzed_at DATETIME,
    PRIMARY KEY (track_id, component)
)

feature_percentiles (   -- corpus-wide normalization stats, one row per raw feature (000037)
    feature_name TEXT PRIMARY KEY,                        -- rms | spectral_centroid | spectral_flux | tempo | crest | onset_variance | loudness_range
    p1 REAL NOT NULL, p5 REAL NOT NULL, p50 REAL NOT NULL, p95 REAL NOT NULL, p99 REAL NOT NULL,
    sample_count INTEGER NOT NULL,
    computed_at DATETIME NOT NULL
)

playlists (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    description TEXT,
    artwork_key TEXT,
    created_at DATETIME,
    updated_at DATETIME
)

download_jobs (   -- queue for remote tracks (000078, track FK dropped in 000086)
    id TEXT PRIMARY KEY,
    track_id TEXT NOT NULL,                 -- no FK: deleting a track keeps its download history
    playlist_id TEXT REFERENCES playlists(id) ON DELETE SET NULL,  -- "add here when done"; not a reason to abort
    quality TEXT NOT NULL DEFAULT '320k',
    state TEXT NOT NULL DEFAULT 'queued',      -- queued | active | done | failed | canceled
    attempts INTEGER NOT NULL DEFAULT 0,       -- incremented by MarkFailed; retry UPDATEs this row
    max_attempts INTEGER NOT NULL DEFAULT 3,
    next_retry_at DATETIME,                    -- NULL for a never-retried job; set on a retryable failure
    last_error TEXT NOT NULL DEFAULT '',
    bytes_done INTEGER NOT NULL DEFAULT 0,
    bytes_total INTEGER NOT NULL DEFAULT 0,
    target_path TEXT NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    started_at DATETIME,
    finished_at DATETIME
)
-- idx_download_jobs_active: UNIQUE(track_id) WHERE state IN ('queued','active')

lyrics (
    track_id TEXT PRIMARY KEY REFERENCES tracks(id) ON DELETE CASCADE,
    content TEXT NOT NULL,
    source TEXT,
    translation_content TEXT NOT NULL DEFAULT '',  -- provider tlyric; rendered as the secondary line
    translation_source TEXT NOT NULL DEFAULT '',
    meta_content TEXT NOT NULL DEFAULT '',
    meta_source TEXT NOT NULL DEFAULT '',
    created_at DATETIME,
    updated_at DATETIME
)

watched_folders (
    id TEXT PRIMARY KEY,
    path TEXT NOT NULL UNIQUE,
    created_at DATETIME
)
```

### Junction Tables (Many-to-Many)

```sql
track_artists        (track_id, artist_id, position) PK(track_id, artist_id)
track_album_artists  (track_id, artist_id, position) PK(track_id, artist_id)
track_genres         (track_id, genre_id,  position) PK(track_id, genre_id)
track_composers      (track_id, composer_id, position) PK(track_id, composer_id)
album_artists        (album_id, artist_id, position) PK(album_id, artist_id)
playlist_tracks      (playlist_id, track_id, position TEXT) PK(playlist_id, track_id)
```

All junction tables cascade delete when parent entity is deleted.

### State Tables (Single-Row)

```sql
player_state (
    id INTEGER PRIMARY KEY CHECK(id = 1),
    queue_track_ids TEXT DEFAULT '[]',   -- JSON array of track IDs
    current_track_id TEXT,
    position REAL DEFAULT 0,
    volume REAL DEFAULT 1.0,
    muted INTEGER DEFAULT 0,
    shuffle INTEGER DEFAULT 0,
    repeat_mode TEXT DEFAULT 'off',
    updated_at DATETIME
)

app_settings (
    id INTEGER PRIMARY KEY CHECK(id = 1),
    language TEXT DEFAULT 'en',
    theme TEXT DEFAULT 'system',
    lastfm_username TEXT,
    auto_check_update BOOLEAN DEFAULT 1,
    start_at_login BOOLEAN DEFAULT 0,
    eq_enabled BOOLEAN DEFAULT 0,
    lrclib_mode TEXT DEFAULT 'prefer_metadata',
    use_online_artist_artwork BOOLEAN NOT NULL DEFAULT 1,
    prefer_local_artist_artwork BOOLEAN NOT NULL DEFAULT 1, -- re-added (000028)
    last_scan_version TEXT NOT NULL DEFAULT '',
    enable_lrclib BOOLEAN NOT NULL DEFAULT 1,
    enable_kugou BOOLEAN NOT NULL DEFAULT 1,
    prefer_local_lyrics BOOLEAN NOT NULL DEFAULT 1, -- renamed from prefer_metadata_lyrics (000022)
    lyrics_folder_enabled BOOLEAN NOT NULL DEFAULT 0,
    lyrics_folder_path TEXT NOT NULL DEFAULT '',
    lyrics_subfolder_enabled BOOLEAN NOT NULL DEFAULT 0,
    lyrics_subfolder_name TEXT NOT NULL DEFAULT '',
    lyrics_secondary_mode TEXT NOT NULL DEFAULT 'translation',         -- none | translation | romanization (000088)
    artist_delimiters TEXT NOT NULL DEFAULT '[";","\\\\",","]',        -- JSON array; empty [] = no splitting
    album_artist_delimiters TEXT NOT NULL DEFAULT '[";","\\\\",","]',  -- JSON array
    genre_delimiters TEXT NOT NULL DEFAULT '[";","\\\\",","]',         -- JSON array
    composer_delimiters TEXT NOT NULL DEFAULT '[";","\\\\",","]',      -- JSON array
    library_analysis_worker_count INTEGER NOT NULL DEFAULT 2,          -- desired analysis-pool worker count; runtime clamps to [1, numCPU/2] (000047)
    normalization_enabled INTEGER NOT NULL DEFAULT 0,                  -- volume normalization (000034)
    normalization_mode TEXT NOT NULL DEFAULT 'off',                    -- off | track | album
    normalization_target_lufs REAL NOT NULL DEFAULT -14,
    normalization_prevent_clip INTEGER NOT NULL DEFAULT 1,
    mood_derivation_version INTEGER NOT NULL DEFAULT 0,               -- bumped on corpus percentile recompute → stales every track's mood (000037)
    crossfade_seconds INTEGER NOT NULL DEFAULT 0,                     -- track-transition overlap in seconds; 0 = off/gapless (000048)
    blend_artwork_during_crossfade BOOLEAN NOT NULL DEFAULT 1,        -- fullscreen cover blend during automatic crossfade (000049)
    high_contrast_lyrics BOOLEAN NOT NULL DEFAULT 1,                  -- fullscreen lyrics glass panel; false is immersive (000050)
    show_player_favorite_button BOOLEAN NOT NULL DEFAULT 0,           -- favorite control visibility in desktop footer and mini player (000076)
    updated_at DATETIME
    -- (also: show_tray_icon, prevent_sleep_while_playing, remote_server_*, show_player_indicator, max_queue_size)
)

library_sync_state (
    id INTEGER PRIMARY KEY CHECK(id = 1),
    delimiters_signature TEXT NOT NULL DEFAULT '',  -- JSON of the 4 applied delimiter lists; compared on sync to decide re-split
    metadata_schema_version INTEGER NOT NULL DEFAULT 0,  -- current extractor field-set version; behind → next SyncFolder force-reparses all files once (000040)
    updated_at DATETIME
)

mini_player_state (
    id INTEGER PRIMARY KEY CHECK(id = 1),
    x INTEGER DEFAULT 0,
    y INTEGER DEFAULT 0,
    width INTEGER DEFAULT 300,
    height INTEGER DEFAULT 300,
    always_on_top INTEGER DEFAULT 0,
    has_position INTEGER DEFAULT 0,  -- 0 until first move/resize; geometry ignored while 0
    updated_at DATETIME
)

cover_cache (   -- persistent remote cover cache (000089)
    url_hash TEXT PRIMARY KEY,   -- sha256 of the remote URL; the same image is fetched once
    path TEXT NOT NULL,          -- flat file name in <DataDir>/cover-cache/; the directory may move
    bytes INTEGER NOT NULL,      -- recorded on write so eviction SUMs without stat-ing files
    mime TEXT NOT NULL,          -- image/jpeg | image/png | image/webp
    last_used INTEGER NOT NULL,  -- unix seconds; the LRU key, updated on every hit
    provider TEXT NOT NULL,      -- legacy single-value identity (000092); reads use cover_cache_links
    external_id TEXT NOT NULL,
    pinned INTEGER NOT NULL,     -- eviction orders pinned rows last (000092)
    url TEXT NOT NULL            -- remote URL, so an evicted image can be re-fetched (000093)
)
-- idx_cover_cache_last_used: INDEX(last_used)
-- idx_cover_cache_identity: INDEX(provider, external_id)
```

```sql
cover_cache_links (   -- many-to-many identity → cover (000097)
    url_hash TEXT NOT NULL,     -- cover_cache.url_hash; one image, several tracks
    provider TEXT NOT NULL,
    external_id TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (url_hash, provider, external_id)
)
-- idx_cover_cache_links_identity: INDEX(provider, external_id)
-- idx_cover_cache_links_hash: INDEX(url_hash)
```

```sql
stream_cache_tasks (   -- per-session stream-cache history (000102)
    id TEXT PRIMARY KEY,
    provider TEXT NOT NULL,
    external_id TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    artist TEXT NOT NULL DEFAULT '',
    quality TEXT NOT NULL DEFAULT '',
    state TEXT NOT NULL DEFAULT 'active',    -- active|done|failed|canceled (000108)
    bytes_total INTEGER NOT NULL DEFAULT 0,
    bytes_done INTEGER NOT NULL DEFAULT 0,
    error TEXT NOT NULL DEFAULT '',
    started_at DATETIME NOT NULL,
    finished_at DATETIME
)
-- idx_stream_cache_tasks_state: INDEX(state, started_at DESC)
-- idx_stream_cache_tasks_identity: INDEX(provider, external_id)
```

```sql
media_requests (   -- authoritative save record (000103)
    id TEXT PRIMARY KEY,
    provider TEXT NOT NULL,
    external_id TEXT NOT NULL,
    track_id TEXT,                           -- latest row; merge may replace it
    desired TEXT NOT NULL,                   -- download|promote
    quality TEXT NOT NULL DEFAULT '',
    state TEXT NOT NULL DEFAULT 'wanted',    -- wanted|queued|running|done|failed|canceled
    phase TEXT NOT NULL DEFAULT '',          -- resolving|downloading|promoting|verifying
    attempts INTEGER NOT NULL DEFAULT 0,
    last_error TEXT NOT NULL DEFAULT '',
    next_attempt_at DATETIME,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL,
    finished_at DATETIME,
    UNIQUE (provider, external_id)
)
-- idx_media_requests_state: INDEX(state, next_attempt_at)

media_request_events (   -- append-only transition history
    id TEXT PRIMARY KEY,
    request_id TEXT NOT NULL,
    state TEXT NOT NULL,
    phase TEXT NOT NULL DEFAULT '',
    detail TEXT NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL
)
-- idx_media_request_events_request: INDEX(request_id, created_at)
```

### Listening Insights Tables

```sql
listening_sessions (
    id TEXT PRIMARY KEY,
    source_device_id TEXT,
    track_id TEXT REFERENCES tracks(id) ON DELETE CASCADE,
    started_at DATETIME,
    ended_at DATETIME,
    listened_seconds INTEGER,
    qualified_play INTEGER DEFAULT 0
)

daily_track_listening_stats (
    source_device_id TEXT,
    local_date TEXT,
    track_id TEXT REFERENCES tracks(id) ON DELETE CASCADE,
    listened_seconds INTEGER DEFAULT 0,
    play_count INTEGER DEFAULT 0,
    PRIMARY KEY (source_device_id, local_date, track_id)
)

playback_attempts (
    id TEXT PRIMARY KEY,
    source_device_id TEXT,
    track_id TEXT REFERENCES tracks(id) ON DELETE CASCADE,
    started_at DATETIME,
    ended_at DATETIME,
    start_position_seconds REAL,
    listened_seconds INTEGER,
    end_reason TEXT -- completed, skipped, stopped; NULL while active
)

daily_playback_attempt_stats (
    source_device_id TEXT,
    local_date TEXT,
    attempts INTEGER,
    completed INTEGER,
    skipped INTEGER,
    stopped INTEGER,
    listened_seconds INTEGER,
    PRIMARY KEY (source_device_id, local_date)
)
```

Analytics queries sum across sources; `source_device_id` remains available for
a future device filter. Snapshot import uses immutable raw IDs and monotonic
per-origin daily counters, so retrying mobile reconciliation cannot duplicate
totals.

`ListeningRepository.RecordSession` writes both tables in one transaction. It
splits elapsed listening time across local calendar days and increments the
daily play count only on the session's ending day when the playback threshold
was reached. `listening_sessions` is retained for 180 days; aggregates remain
available for all-time insights. Playback attempts are separate from listening
sessions: one attempt spans pause/resume and seek, starts asynchronously after
playback starts, and is finalized by the same bounded background writer.
Completion Rate is `completed / (completed + skipped + stopped)`; Skip Rate
uses `skipped` as its numerator. Raw attempts are retained for 180 days while
daily aggregates remain for all-time rates; startup converts unclosed attempts
left by a crash into `stopped` attempts.

`ListeningRepository.GetListeningInsights` also returns `streak_days`: the current
consecutive local-calendar-day listening streak, beginning today when active or
yesterday otherwise; a second missed day resets it to zero. It is calculated
from all listening aggregates, independently of the selected insight range.
`ListeningRepository.GetLibraryInsights` returns `library_growth`, calculated
from the indexed `tracks.created_at` column. Bounded periods first count tracks
before the requested range and aggregate additions only within that range, then
build the cumulative daily series in memory. All-time insights aggregate once
per local calendar year. This avoids a full-library count for every chart point.

### EQ Tables

```sql
eq_profiles (
    id TEXT PRIMARY KEY,
    preset_key TEXT NOT NULL DEFAULT '', -- stable built-in key; empty for user profiles
    name TEXT NOT NULL,
    is_active INTEGER DEFAULT 0,
    is_default INTEGER DEFAULT 0,
    created_at DATETIME
)

eq_bands (
    profile_id TEXT REFERENCES eq_profiles(id) ON DELETE CASCADE,
    band_index INTEGER,
    frequency REAL NOT NULL,
    gain REAL DEFAULT 0.0,
    bandwidth REAL DEFAULT 1.0,
    PRIMARY KEY (profile_id, band_index)
)
```

### Indexes

```sql
idx_tracks_album_id             ON tracks(album_id)
idx_tracks_sort_title           ON tracks(sort_title)
idx_tracks_is_favorite          ON tracks(is_favorite)
idx_tracks_analyzed_version     ON tracks(analyzed_version)        -- pending-DSP scan (000034)
idx_tracks_mood_derived_version ON tracks(mood_derived_version)    -- stale-mood scan (000038)
idx_artists_normalization_key   ON artists(normalization_key)
idx_albums_normalization_key    ON albums(normalization_key)
idx_genres_normalization_key    ON genres(normalization_key)
idx_composers_normalization_key ON composers(normalization_key)

-- Junction reverse-lookup indexes (000035): second-column scans / orphan-cleanup anti-joins
idx_track_artists_artist_id        ON track_artists(artist_id)
idx_track_album_artists_artist_id  ON track_album_artists(artist_id)
idx_track_genres_genre_id          ON track_genres(genre_id)
idx_track_composers_composer_id    ON track_composers(composer_id)
idx_album_artists_artist_id        ON album_artists(artist_id)
idx_listening_sessions_started_at  ON listening_sessions(started_at)
idx_listening_sessions_ended_at    ON listening_sessions(ended_at)  -- retention cleanup
idx_daily_track_listening_stats_date ON daily_track_listening_stats(local_date)
```

## Repository Patterns

### TrackRepository — Key Queries

**`GetAll`** and **`GetPaginated`**: Complex SELECT with `LEFT JOIN album_artists`, `LEFT JOIN track_artists`, `GROUP_CONCAT` for aggregating related artists into a comma-separated string, then parsed back into structs.

**`GetByIDs`**: Builds dynamic `IN (?, ?, ...)` placeholder, then re-orders results to match input ID order (SQLite doesn't guarantee order for IN queries).

**`GetByArtistID`**: Joins through `track_artists` junction table.

**`AlbumArtistIDsByPathPrefix`**: `SELECT DISTINCT taa.artist_id FROM tracks t JOIN track_album_artists taa … WHERE t.path LIKE ? || '%'` — distinct album-artist IDs of tracks under a folder. Used by local artist-image mapping (`artist.jpg`); avoids loading full track DTOs (whose `AlbumArtists` `GetByPathPrefix` doesn't populate).

**`GetMostListened`**: `ORDER BY play_count DESC LIMIT ?`

**`GetRecentlyPlayed`**: `ORDER BY updated_at DESC LIMIT ?` (updated when play count increments)

**`GetRecentlyAdded`**: `ORDER BY created_at DESC LIMIT ?` (track import time). Remote rows are excluded until they earn a place: `play_count > 0` or a `stream_cache` row with `complete = 1` for the same provider/external id. Local rows always pass, so registering a recommendation list does not flood the view with unplayed shells.

**`Upsert`**: `INSERT ... ON CONFLICT(path) DO UPDATE` using sqlx named parameters. The scan is authoritative for every tag column except `artwork_key`, `provider` and `external_id`: an empty incoming value never clears an existing one (`COALESCE(NULLIF(excluded.x, ''), x)`), so a rescan of a file without embedded art keeps a backfilled cover and a downloaded row keeps its remote identity.

**`Upsert` (albums)**: same conflict rule, keyed by `id`; `artwork_key` keeps its value when the incoming one is empty.

**Junction `Set*` methods**: Wrapped in a transaction — DELETE existing junction rows, then INSERT new ones with positional ordering.

### AlbumRepository — Key Queries

**`GetByArtistID`**: UNION of three conditions:

1. Albums where artist is in `album_artists`
2. Albums where artist is in `track_artists` of any track in the album
3. Albums where artist is in `track_album_artists` of any track in the album

**`DeleteOrphaned`**: `DELETE FROM albums WHERE id NOT IN (SELECT DISTINCT album_id FROM tracks WHERE album_id IS NOT NULL)`

### PlaylistRepository — Track Ordering (LexoRank)

**`AddTrack`**: INSERT with LexoRank position string.

**`RemoveTrack`**: DELETE the row. No position reindexing needed — LexoRank strings are independent.

**`UpdateTrackPosition`**: UPDATE single track's LexoRank position.

**`UpdateTracksPositions`**: Batch UPDATE positions in a transaction (used for rebalancing).

**`GetTracks`**: `JOIN tracks ON ... ORDER BY pt.position, pt.track_id`

## ID Generation

All entity IDs are deterministic UUID v4-style strings derived from MD5 hash of a seed string:

- Track: MD5(file path)
- Artist: MD5(normalization_key)
- Album: MD5(normalization_key + primary_artist_normalization_key)
- Genre/Composer: MD5(normalization_key)
- Playlist: random UUID v4

This ensures the same file always gets the same track ID, and the same artist name always maps to the same artist entity, enabling safe upserts without collision.
