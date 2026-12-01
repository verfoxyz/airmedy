# UI System

<!-- toc -->
- [Summary](#summary)
- [Mobile library sync](#mobile-library-sync)
- [Tech Stack](#tech-stack)
- [Routing](#routing)
- [Search Page (`/search`)](#search-page-search)
- [Last.fm Page (`/lastfm`)](#lastfm-page-lastfm)
- [Mobile Pairing UI](#mobile-pairing-ui)
  - [Cached Route Data Refresh](#cached-route-data-refresh)
  - [Favorite-only invalidation](#favorite-only-invalidation)
  - [Mini Player Window Lifecycle](#mini-player-window-lifecycle)
- [CSS Variables & Theming](#css-variables-theming)
  - [Static Variables](#static-variables)
  - [Dynamic Variables (Artwork-Derived)](#dynamic-variables-artwork-derived)
- [Glass-Morphism Surfaces](#glass-morphism-surfaces)
- [Layout Chrome and Typography](#layout-chrome-and-typography)
- [Main Layout Sidebar](#main-layout-sidebar)
- [Track Table (`TrackTable.vue`)](#track-table-tracktablevue)
  - [Architecture](#architecture)
- [Context Menu System](#context-menu-system)
  - [Player Footer Quick Settings](#player-footer-quick-settings)
- [Modal & Dialog System](#modal-dialog-system)
- [Chip Input (`components/settings/DelimiterInput.vue`)](#chip-input-componentssettingsdelimiterinputvue)
- [Settings Panels](#settings-panels)
  - [Library Settings (`components/settings/LibrarySettings.vue`)](#library-settings-componentssettingslibrarysettingsvue)
  - [Download Settings (`components/settings/DownloadSettings.vue`)](#download-settings-componentssettingsdownloadsettingsvue)
  - [Playback Settings (`components/settings/PlaybackSettings.vue`)](#playback-settings-componentssettingsplaybacksettingsvue)
  - [About Settings (`components/settings/AboutSettings.vue`)](#about-settings-componentssettingsaboutsettingsvue)
- [UI Primitives (`@airmedy/ui`)](#ui-primitives-airmedyui)
  - [MarqueeText (`packages/ui/src/MarqueeText.vue`)](#marqueetext-packagesuisrcmarqueetextvue)
  - [Slider (`packages/ui/src/slider/Slider.vue`)](#slider-packagesuisrcsliderslidervue)
  - [Checkbox (`packages/ui/src/checkbox/Checkbox.vue`)](#checkbox-packagesuisrccheckboxcheckboxvue)
  - [Tooltip (`packages/ui/src/tooltip/Tooltip.vue`)](#tooltip-packagesuisrctooltiptooltipvue)
  - [TabSwitcher (`packages/ui/src/TabSwitcher.vue`)](#tabswitcher-packagesuisrctabswitchervue)
- [Home Analytics](#home-analytics)
- [Interactive Polish](#interactive-polish)
  - [Development Tools Overlay](#development-tools-overlay)
- [Track Table (`TrackTable.vue`)](#track-table-tracktablevue)
- [Mini Player Glass Panel](#mini-player-glass-panel)
- [Internationalization](#internationalization)
- [Performance Notes](#performance-notes)
  - [Fullscreen romanization](#fullscreen-romanization)
<!-- /toc -->

## Summary

The frontend is a Vue 3 SPA built with Vite 5, TailwindCSS v4, and Pinia. It uses a glass-morphism design system with dynamic artwork-based color theming. All views are lazy-loaded except Home. Track lists use virtual scrolling for performance.

## Mobile library sync

An Online device in Settings → Mobile opens `/settings/mobile-devices/:deviceId/sync`.
The desktop-only view reuses shared Radio, TabSwitcher, Input and Checkbox
primitives and virtualizes its selector. It supports all-library sync or one
active selected source tab: artists, albums, genres, or regular playlists;
Favorites and smart playlists are not selectable. It owns and
disposes subscriptions to pairing and `mobile-library-sync:updated` events. An
active plan also polls its status once per second, so percentage progress
remains current if a desktop runtime event is missed; polling stops when the
plan finishes or the view unmounts. A poll response is ignored if a newer event
has already completed, replaced, or advanced that plan, preventing stale active
state from restarting the spinner or moving progress backward. Status IPC omits
the immutable sync manifest. Its status is rendered inline in the
existing sync-selection panel with a quiet divider, status label, percentage,
and a thin progress bar rather than a separate card or technical asset counts.
The selection panel is a headerless `SettingSection` (`panel` variant), so it
inherits the same Settings card treatment without duplicating the page title.
The view uses the same centered `max-w-3xl p-8` content container as Settings.
Its Sync action and scope choices remain disabled for the full lifetime of an
active plan, the action shows a rotating sync icon, and duplicate sync requests
are prevented while transfer is in progress. While a new sync plan is being
created, the previous completion percentage is replaced with an indeterminate
progress bar. When a selected-items table is
shown, a light theme-safe overlay with a centered spinner blocks edits until
that plan completes.

## Tech Stack

| Library              | Version | Purpose                              |
| -------------------- | ------- | ------------------------------------ |
| Vue 3                | 3.x     | Component framework, Composition API |
| Vite                 | 5.x     | Build tool, HMR                      |
| TailwindCSS          | 4.x     | Utility CSS, CSS-first config        |
| Pinia                | 3.x     | State management                     |
| Vue Router           | 4.x     | Hash-based routing                   |
| vue-i18n             | -       | Internationalization (12 locales)    |
| vue-virtual-sortable | 3.x     | Virtual list with DnD support        |
| Radix Vue            | -       | Headless accessible components       |
| Lucide Vue           | -       | Icon library (thin-stroke)           |

## Routing

Hash history mode (`createWebHashHistory`). All views lazy-loaded except HomeView.

| Route             | View                 | Notes                                          |
| ----------------- | -------------------- | ---------------------------------------------- |
| `/`               | HomeView             | Overview carousels and listening analytics tabs |
| `/recently-added` | RecentlyAddedView    | TrackCard grid, tracks sorted by import date   |
| `/albums`         | AlbumsView           | Album grid                                     |
| `/albums/:id`     | AlbumDetailView      | Hero + track table                             |
| `/artists`        | ArtistsView          | Artist grid                                    |
| `/artists/:id`    | ArtistDetailView     | Albums + tracks                                |
| `/tracks`         | TracksView           | Full track table (virtualized)                 |
| `/genres`         | GenresView           | Genre list                                     |
| `/genres/:id`     | GenreDetailView      | Genre tracks                                   |
| `/composers`      | ComposersView        | Composer list                                  |
| `/composers/:id`  | ComposerDetailView   | Composer tracks                                |
| `/search`         | SearchView           | Local / cloud search, one mode at a time       |
| `/lastfm`         | LastFmView           | Persisted recommendation cards                 |
| `/lastfm/lists/:kind` | LastFmListView   | One recommendation list                        |
| `/playlists/:id`  | PlaylistDetailView   | Playlist hero + tracks                         |
| `/settings`       | SettingsView         | Tabbed settings (General/Library/EQ/About)     |
| `/mini-player`    | MiniPlayerWindowView | Separate Wails window                          |

The `/mini-player` route bypasses the MainLayout wrapper and renders directly.

Detail pages (`/lastfm/lists/:kind`, `/playlists/:id` including the virtual
Favorites playlist) share `StickyDetailBar.vue`: the whole content area is the
one scroller, the hero scrolls with it, and an `IntersectionObserver` on a
sentinel after the title reveals a 56px glass `role="toolbar"` with
back / title / play / shuffle / more / search. The bar's search is v-model'd to
the page's filter and its more menu reuses the page's existing actions.
`PlaylistDetailView` keeps the hero visuals but sets `body-fill-height=false`
and renders `TrackTable` with `virtual-scroll=false auto-height`, so the list no
longer owns a separate scrollbar. Pages without a hero (for example Recently
Added) do not use the bar.

## Search Page (`/search`)

`SearchView` owns the local/cloud switch (a `TabSwitcher`, default local). The two
branches are separate stores because their result models differ:

| Mode | Store | Rows |
|---|---|---|
| Local | `stores/search.ts` | library entities (`tracks`, `albums`, artists, playlists, composers) |
| Cloud | `stores/catalog.ts` | `(provider, externalId)` hits with a per-row state |

Both stores are session-scoped and keep what the user already loaded: returning to
`/search` or switching local/cloud with an unchanged keyword restores the existing
rows instead of re-querying. `ensureSearch(keyword)` only starts a request when the
keyword changed, no result exists yet, or an empty cloud page needs retrying; the
cloud store keeps `rows`, the paging offset and the active source. Nothing survives
an app restart. A refresh button beside the search box forces the current branch to
re-query: local refreshes silently, cloud restarts from page 1.

The keyword drives whichever branch is on screen; switching modes applies the
current keyword to the branch being entered, but only queries when that branch
cannot answer it from its stored state, so neither branch can show results for a
different keyword. Both branches survive a switch because their stores keep the
response.

`components/catalog/CatalogResults.vue` is the cloud branch (presentational; the
store does search, paging and saving): a **multi-select** source bar (`全部` plus one
toggle per source the plugin reported through `describe`; no selection = all sources),
rows showing **title**, **artist**, and one **source badge per contributing provider**
(a cross-source duplicate is one row with several badges), a state chip
(`in_library` / `downloading` / `failed`; every in-flight phase reads as
`downloading` and a `saved` row renders no chip), an inline chip per failed
source, a 5-row first screen, and a "load more" that adds 10 merged rows each time
(capped at 100). The source selection persists across restarts
in `localStorage` (`airmedy.catalog.sources`); the candidate drawer's selection (see
`search-candidates-plan.md`) is independent. `SearchView` calls
`CatalogService.GetCatalogSources()` on mount and on activation, so the chips are
selectable before the first keyword and reflect a plugin enabled/disabled in
settings; the call does not run a search, and a failure falls back to the sources
reported by the next search response.

Per-row actions (`收藏`, `加入歌单`) both register the track and upsert one media
request; the request worker promotes a cached stream copy or queues a download. The
playlist switch only gates the automatic path. `播放` is separate from saving:
`CatalogService.PrepareCatalogPlayback`
registers the row without enqueuing a download and returns its track id, which
the player then streams through the cache (an imported file plays from disk). A
downloadable row is playable before it is saved, and an `in_library` row keeps
the play entry while its save actions are hidden. A row that is not downloadable
is disabled with a reason (`blocked_reason`, worded by the frontend), and an
`in_library` row hides the save actions instead of offering a second download —
unless it carries `local_track_id` (the song is in the library through an
imported file), where favorite/playlist reuse that row and a separate
`download_anyway` button asks for the provider's copy. A `failed` row offers
nothing extra: requesting it again reuses the failed job via the download queue.

Right-clicking a row opens the same actions as a menu, plus what only fits there:
`播放`, `添加到队列` (prepared like play, then appended), `开始电台`,
`添加到歌单 ▸`, one save slot (`保存到资料库`; `收藏` for an `in_library` row;
`下载中…` and disabled while a task exists), `仍然下载` (enabled only for a
blocked row, with `blocked_reason` as its hint), and `复制「艺人 - 标题」` /
`复制来源信息` (the `provider/external_id` identity — the `catalog.search`
contract carries no web URL). Unavailable entries are disabled, never hidden, so
the order never jumps, and each action emits the same event as its inline button.
The shared `ContextMenu` closes on an outside click, Escape, and only those scrolls that
can move the anchor it was opened from. That judgement belongs to `useContextMenu`, not
to the component: the composable records the element the `contextmenu` event targeted and
closes when the anchor left the document, when the window or document itself scrolls, or
when one of the anchor's ancestors scrolls. Any other scroller — the lyrics panel
following the current line, another pane, a header synced to the body — leaves the menu
open, and so does the submenu's own overflow. An open that yields no anchor (a
synthesised event) falls back to closing on any scroll.

Rows render covers from a **host-local asset URL** and load them lazily per row.
`CatalogResults` observes each row with a 200px preload margin; only a row that enters
the viewport asks `GetCatalogCovers` for its artwork. Rows visible in the same turn are
coalesced into one call (at most 10 rows per call, the rest on the next turn). At most
four preloads are in flight, a row renders only after its image settled, and a failed
row keeps the placeholder without retrying on the same page. `cover_url` remains only
as the remote URL used for saving and debugging, never as an `<img>` source.

After `download:done` the page re-reads the row by identity through
`GetCatalogRowStates`, because the merge deletes the remote row that the event's
track id pointed at. `task:updated` (a request or cache row changed) and a matching
`library:track-updated` schedule the same read for **all visible rows in one batch**,
throttled by 350 ms, so a finished promotion turns "task created" into "in library"
without a new search. Events for identities the page is not showing are ignored, and
`dispose()` releases both listeners plus the pending timer.

Page-level failures travel as machine kinds in `error_kind` (`no_sources`,
`source_unavailable`, `invalid`, `unavailable`) and are worded in the
`cloud_search` locale namespace; the Go binding never returns a sentence for them.

## Last.fm Page (`/lastfm`)

`views/LastFmView.vue` is the sidebar entry directly below Search. It renders one
card per persisted recommendation list on the same `VirtualizedGrid` as the
album grid (180px minimum column, 45px gap, square covers) and opens the detail
at `/lastfm/lists/:kind` in card order: **Discover** (`lastfm.discover`),
**Weekly Echo** (`lastfm.weekly_echo`), **For you** (`lastfm.similar_tracks`),
**Top tracks** (`lastfm.top`). Each card borrows the album card's cover
(`rounded-lg`, `ring-foreground/[0.06]`, hover scale), a 1–4 cover mosaic, the
title, and track count + total duration (no artist/composer line); the weekly
card replaces the duration with its `MM/DD – MM/DD` window. Hovering reveals
**play all** (the album card's centred `bg-foreground` button) and a smaller
outline **shuffle**; the cover's top-right corner carries only the per-card
refresh button (no *more* menu). Play/shuffle read the stored rows, resolve the
playable ones through the catalogue, and start the shared player; shuffle
randomizes the resolved IDs. A row that fails to resolve is skipped and the page
words it through the play notice (`play_matching`, `play_unavailable`,
`play_skipped {count}`). The header carries labelled buttons — **Refresh all**
(`RefreshCw` + `lastfm.refresh_all`, spinner and `lastfm.refreshing` while
running) and **Auto refresh** (`Switch` + `lastfm.auto_refresh`, stored in
`localStorage`, not a settings key); below `sm` only the icons remain.

The lists are **persisted**. `LastFmService.ListRecommendationLists(autoRefresh)`
reads the database; only a list that was never built (or a missing kind) triggers
one build. `autoRefresh` comes from the page toggle: when true, a discover list
older than 12 hours is rebuilt and the cached (24h) weekly chart list is checked
for a newer completed week. `GetRecommendationList(kind)` returns the stored rows.
Reopening the page or the app therefore costs no Last.fm request until the user
refreshes, except for those explicit checks.

Weekly lists are stored one per week under `weekly_echo:<from>`; the card uses the
newest one.

Refresh is explicit and reports whether it changed anything:

- `RefreshAllRecommendationLists()` and `RefreshRecommendationList(kind)` return
  `RefreshResult{kind, added, removed, changed}` from a before/after diff of the
  stored `match_key` sets; an unchanged rebuild leaves `changed=false`;
- the header button refreshes every list; a card's own button touches only that
  kind — the other lists and their `updated_at` stay unchanged; for
  `weekly_echo` it re-fetches the newest completed week;
- `changed=true` plays the card icon's one-shot 400ms turn and marks the kind in
  memory; the detail page consumes that mark on its next visit and plays the
  rows' staggered left-slide entrance once (280ms, 40ms per row, first 20 rows).
  A detail refresh with `changed=true` plays it immediately; the weekly endpoint
  returns no result, so its change is diffed from the loaded rows;
- the weekly detail refreshes the week it is showing through
  `RefreshWeeklyEchoWeek(from)`;
- a failed Last.fm request keeps the stored rows;
- a refresh bypasses the 30-minute similar-answer cache.

All row and icon animations are skipped under `prefers-reduced-motion`.

The **Discover** list is rebuilt from the merged weekly seed set (ten track and
ten artist seeds, see "Recommendation seeds" below), so a local listening history
steers it without scrobbles. Expansion walks `track.getSimilar`, similar artists'
top tracks, seed-artist tags and finally the site chart inside one 30-request
budget shared with the recent-scrobble exclusion set (three pages). Local
matches, the seed rows and the last month's scrobbles are dropped, then the
shared diversity selector enforces the artist/album/adjacency limits; the list
caps at 100 rows, 20 per page. The unexpanded remainder is the candidate pool stored in
the list's `payload`; `LoadMoreRecommendationItems(kind)` appends the next 20 and
re-expands once when the pool runs out. `has_more` is true while the pool is not
empty.

The **Weekly Echo** list reads `user.getWeeklyChartList` once a day, takes the
newest window whose `to` has already passed, and fetches `user.getWeeklyTrackChart`
with those exact bounds (an arbitrary window answers empty). Rows keep Last.fm's
`playcount` and the window; `GetWeeklyEchoWeek(from)` builds or reads one week and
reports `prev_from` / `next_from` among completed weeks only.

Building keeps the previous rules for the two older lists: top tracks are one
`user.getTopTracks` (`overall`, limit 50) request. The **For you** list is built
seed by seed: the merged weekly track seeds (falling back to the first ten usable
top tracks when none exist) seed `track.getSimilar` (limit 10 each), and an empty
answer falls back to `artist.getSimilar` (limit 3) then each similar artist's
`artist.getTopTracks` (limit 5). Each seed's new rows are written to the store and
emitted as `lastfm:recommendation-items-added` (`{kind, items}`), appended in seed
order then Last.fm order. A song several seeds recommend is kept once; the list
is capped at 50. Seeds never recommend themselves; local files are **kept** and
become playable through the shared queue.

Matching continues in the background and writes each result back to
`lastfm_recommendation_items`, so the status survives a restart; the worker only
processes rows with `matching = 1`. It runs five workers, one per source (`wy`,
`kg`, `tx`, `kw`, `mg` in priority order). Before any worker starts, the local
matcher (`MatchLocalTrack`) checks whether the song is already on disk; a hit is
reported as in-library with its `local_track_id` and no source is searched. That
lookup is title + artist set (order and separators ignored); duration is a hint
(≤10s is normal, a larger difference still matches but the row shows the
"questionable track" chip). The row drops `provider`, `external_id` and `sources`
on that path, because a promoted row keeps its remote identity: the chip must
read "in library" (the frontend gives `state = in_library` / `local_track_id`
precedence over `provider`, and hides save). When a merge or a library update
makes a row local, `track:merged` refreshes every stored list;
`library:track-updated` drops the shared cache entry for the track's identity,
resets every stored row with that `match_key` to `matching`, and re-runs matching
(local-first). Promoted/downloaded rows are additionally rewritten immediately to
`in_library` with the survivor's `local_track_id`, the stale per-source cache is
cleared, and one `lastfm:recommendations-matched` event is emitted per changed row.
Otherwise a worker searches only its own source; a miss puts the row back for the
other workers, and a per-row tried set guarantees each row/source pair is
searched once. A row becomes `no_source` only after every source answered
without a playable row; a page where every source request errored writes no
answer, so a temporarily unavailable provider cannot poison the cache.

Matching first consults the shared persistent cache (`lastfm_match_cache`, keyed
by artist + title only, so every list and every restart shares one answer): a
provider identity for 14 days, an in-library hit for 30 days, `no_source` for 3
days, and a suspicious local hit for 7 days. A hit is applied without any source
request. Missing entries fall through to the in-memory per-source cache (30
minutes per list kind + identity + source). The cache is written when a row
settles, pruned on write and at startup (expired rows first, newest 5000 kept).
A manual row refresh, a playback failure, and a library import all delete the
entry for that identity.

A list rebuild inherits the previous version: rows whose `match_key` is still
present copy provider / external id / local id / suspicious / source fields and
cover from the stored row and skip the queue, while only new identities are
matched. `no_source` is not copied from the stored row; it is re-applied only
while its cache entry is unexpired, so a source that later lists the track is
retried.

Rows are updated through `lastfm:recommendations-matched` with `{kind, items,
done}`, batched every 300–500 ms. `kind` is empty for a combined initial run,
names the list for a single-list refresh, and carries `weekly_echo:<from>` for a
weekly run; the detail page accepts both its route kind and that suffix. The page
replaces rows by `match_key` (artist + `\0` + title); a row is
`matching` until a source hits, then shows its provider and the shared play/save
actions. `done` is authoritative for the current list: no row stays `matching`,
and unresolved rows read "no match". The cards page reloads the summaries on
`done`.

The detail page is `/lastfm/lists/:kind` and uses the album-detail frame
(`DetailPageLayout` + `DetailHero`): back button, gradient surface, the same 1–4
cover mosaic (`48×48`), title, and `track count · total duration` metadata. The
action row reuses `DetailsButton`: **play** (contained), **shuffle** (outline),
and a **more** outline button whose menu refreshes this list or all lists. A
right-aligned `Search` + `Input` filters the loaded rows locally by title and
artist. The weekly detail adds `ChevronLeft` / `ChevronRight` week navigation
(`GetWeeklyEchoWeek(from)`, `prev_from` / `next_from` disabled at the ends) and
each row shows its `lastfm.plays_count`; the discover detail ends in a
**load more** button (`LoadMoreRecommendationItems`, disabled at `has_more=false`).
The rows are a table (`TopTrackRow`): a sticky header with `# / Title / Artist /
Status / Actions`, 56px rows, `px-2`, no per-row rounding. The title column
starts with a 40×40 `rounded-md` cover (placeholder icon when Last.fm has none
or the image fails), so artwork does not need its own column.
Columns come from one shared constant (`lib/lastfmRowColumns.ts`):
`48px / minmax(180px,1.2fr) / minmax(140px,1fr) / 120px / 96px` at `@md`; below that
the artist column is hidden and its name renders as a subtitle under the title.
The status column shows one chip: matching / no match / suspicious / in library /
matched from a source. Row number becomes a playing icon for the current local
row; hover reveals play, save-or-favorite and more (the more button opens the
same `useLastFmRowMenu` menu as right-click). Title click and double-click play;
the artist opens its page once the row resolves. Weekly play counts stay beside
the title. Playable-row parsing comes from the shared `lib/lastfmTracks.ts`.
Once the hero title scrolls out of the page's scroller, a 56px glass toolbar
slides in at the top of the content area (back, truncated title, play, more, and
a search icon that expands to a 220px `Input`); visibility comes from an
`IntersectionObserver` on a sentinel under the title, rooted at the page's scroll
container — no scroll listener. The sticky search shares `searchQuery` with the
hero search. Because the route name is shared, the view watches the parameter and
reloads when the user moves between cards. A row's context menu (`useLastFmRowMenu`) mirrors a library row: **play**, **play
next**, **add to queue**, **start radio**, **add to playlist ▸**, **save to
library** (or **favorite** once in library), **go to artist/album**, **copy
artist and title**, then **refresh this track's source**
(`RefreshRecommendationItem(kind, match_key)`), **dislike this track** and
**dislike this artist**. Unavailable actions stay in place and are disabled
(play actions while the row is `matching`); the play/queue/playlist/favorite
paths resolve the row through the same `preparePlayback` registration as the
play button. Refresh deletes the shared match cache entry, clears that row's
cached source results and failed providers, resets it to `matching`, persists it
and re-queues it through the same workers. Other rows keep their caches and no Last.fm content request is made. A
row already `matching` disables the action.

Cover priority is fixed: a real Last.fm image (`LastFmTrack.ImageURL`, placeholder
already filtered out by the client) wins, then the matched source's `cover_url`,
then the cover cache for the provider identity. A local match has no remote cover,
so the backend returns its embedded artwork as `/artwork/<artwork_key>?size=sm`.
An empty result renders `TopTrackRow`'s music-note placeholder; the row also treats
the Last.fm star placeholder URL as empty. A failover reset restores the remembered
Last.fm row, cover included, before the next source is searched.

**Recommendation seeds.** The "For you" and discover builders seed from a merged
set instead of the raw Last.fm top tracks: local listening time in the last 90
days (weight 1.0), local `tracks.play_count` (0.9), tracks that appear in a
playlist (0.7), Last.fm `user.getTopTracks(overall)` (0.6) and
`user.getTopArtists(6month)` (0.5). Tracks dedupe by normalised artist+title and
artists by `ArtistSetKey`; the final set is 10 track seeds plus 10 artist seeds.
When local history exists, Last.fm-only seeds are capped at 40%, so an imported
library steers recommendations without scrobbles. The set is cached per ISO week
and a new week keeps half of the previous seeds, so recommendations drift instead
of jumping. With no local history and no usable Last.fm answer, the library's top
genres (`GetTagTopTracks`) and the site chart form a "general" fallback.

**Diversity.** Discover rows and radio batches share one selector: at most two
tracks per artist, at most one per album (album identity is artist+album), no two
adjacent tracks by the same artist, and — as a consequence of the cap — at least
three artists in the first ten rows whenever the pool allows it. When the rules
leave the list short, the album rule relaxes first, then the adjacent-artist
rule; the per-artist cap stays hard. "Load more" passes the existing per-artist
counts so the limit stays global.

**Radio.** `useLastFmRadioStore` starts a session from a track (context menu),
the detail page's radio button, a recommendation card, or a cloud search row
(the last two pass the matched provider identity so the seed skips a re-search).
`StartRadio` builds the first 20 tracks: `track.getSimilar`, then the seed's
similar artists' top tracks, then the artist's tags. Candidates already owned
locally, heard in the last 30 days, or present in the queue are skipped, and only
rows that resolve to a playable source are returned (the frontend plays the seed
plus that batch). The radio then appends 10 tracks whenever fewer than 5 remain,
using the current track as the new seed; refills are single-flight and retry
once. `radio:state` drives the closable `RadioTower` marker in the queue drawer,
queue panel and mini player, and `radio:queue-appended` shows the "N tracks
added" notice. The session is in-memory: ordinary playback replacing the queue or
an emptied queue ends it, while next/previous inside the queue keeps it on.

**Dislikes.** A local exclusion list (`dislikes`, kind `track` / `artist`) hides
an identity from Discover, the recommendation lists and radio. By default it
touches neither the library nor the Last.fm account; with Settings → Dislikes →
"delete local files on dislike" on, the mark also deletes the matching local
audio through `DeleteTrackFile` or the matching remote row through
`RemoveTrackFromLibrary` (row, stream cache and cached audio, saved lyrics;
a local row also removes the file and unreferenced artwork), advances playback
when the current track is removed, and the UI
always confirms first, even with the toggle off (`DislikeConfirmDialog.vue`: plain
mark confirmation off, delete-and-mark with the file count on; artist-level needs
the acknowledgement). Enabling the toggle asks for its own confirmation. A partial delete failure is reported without dropping the
mark. The dislike always purges its recommendation rows, candidate-pool entries
and match-cache keys in one transaction, while the `dislikes` snapshot keeps the
name visible in Settings. `Dislike(kind, match_key, title, artist)`,
`Undislike(id)` and `ListDislikes()` back `stores/dislike.ts`, which caches the
sets for instant filtering; `dislike:updated` carries the full list and refreshes
that cache. The detail-row menu offers **don't like this track** and **don't
like this artist**; the settings **Dislikes** category lists both kinds with a
remove action. While Last.fm radio is on, the player footer's `ThumbsDown`
button excludes the playing row and immediately advances.

Filtering applies in memory and in persistence: `discoverItems`, the radio
candidate chain and the seed builders skip the excluded identities,
`LoadMoreRecommendationItems` drops excluded stored candidates, and every
`SaveRecommendationList` rewrite filters before writing, so a refresh never
restores an exclusion. Un-disliking invalidates the seed and discover caches;
the next refresh or refill may return the song or artist. The frontend hides a
row from the rendered list immediately, so the page does not wait for a refresh.

A remote row whose audio fails to load reports the failed provider identity to
the recommender (`PlayerService.AddPlaybackFailureListener`). That provider is
remembered and skipped for the row, its cached match is dropped, and the row is
pushed back to `matching` with a `done:false` update while the remaining sources
are searched. The page keeps such a re-queued row `matching` through an earlier
worker run's `done` frame; another hit restores the actions, and exhausting every
source ends in `no_source`.

An unconnected page routes to `/settings/integrations`.

`SearchView` still consumes `/search?q=` on mount and activation for the search
shortcut.

## Downloads & Tasks Page

`views/DownloadsView.vue` reads the `tasks` store (`stores/tasks.ts`), which loads
`DownloadService.ListTasks()` — one row per media request plus stream-cache sessions,
newest first. Four tabs show counts and only their own rows: **all** (the default,
every run once), **in progress** (`active`), **completed** (`done`) and **errors**
(`failed`/`canceled`). Every row carries a request/cache kind badge; a request row
shows its phase (`resolving`/`downloading`/`promoting`/`verifying`) as the status
text, and offers cancel while it runs or retry after it failed (`CancelTask`/
`RetryTask`). A cache row has no actions. The main label is the resolved title, with
the track id in dim monospace beside it; when only the id exists it is shown once.

The header's **clear history** action opens `ConfirmDialog`; confirming calls
`ClearTaskHistory()` and reloads. The store also listens to `task:updated`, so a
download finishing while the page is open moves to the completed tab without
re-entering. `dispose()` releases that listener (called from `App.vue`).

## Mobile Pairing UI

`MobileDevicesSettings.vue` is a separate Settings category from browser Remote
Control. It selects one reachable LAN address for the pairing QR, lists trusted
mobiles with broker-session Online/Offline badges, and invokes revocation. MQTT
port selection and recovery are automatic implementation details and are never
shown or configured in the UI. `mobilePairing.ts`
owns the `pairing:request` Wails subscription and its cleanup; the globally mounted
`MobilePairingDialog.vue` accepts or rejects a pending request even when Settings
is not open. `NetworkAddressList.vue` and `useNetworkInterface.ts` are shared by
this page and `RemoteServerSettings.vue`, so address cards, selection, copy state,
interface icons, labels, and tooltips remain identical. The protocol itself is
documented in [mobile pairing](../pairing/README.md).

The same panel has a short-lived **Broadcast pairing signal** action. It explains
that desktop sends the 30-second signal so ready devices can find and connect to
it, rather than exposing the transport term “broadcast”. While mDNS is active it
displays a pulsing status and backend-derived 30-second countdown, can stop early,
refreshes on `pairing:broadcast-changed`, and clears its interval and Wails event
listener on unmount.

Trusted mobile-device status uses the semantic `--status-online` token for the
Online badge (green in every theme); Offline continues to use `--text-muted`.
While a device has an active mobile-library sync plan, its Delete action is
disabled in both the row actions and context menu; the panel refreshes this
state on `mobile-library-sync:updated`.

The pairing QR guidance includes a theme-safe FAQ link (`?`, underlined label,
and chevron) that opens the Mobile Sync FAQ in the system browser.

### Cached Route Data Refresh

`MainLayout` and entity explorer routes use `KeepAlive` to preserve UI state.
`useLibrarySync` therefore treats Wails library data events as invalidations:
the currently visible view reloads silently (with closely spaced events
coalesced), while a deactivated cached view is marked dirty and reloads only
when `onActivated` runs. This preserves scroll/filter state and avoids fetching
data for routes the user cannot see. `library:track-updated`, `library:updated`,
and non-background `library:sync-finished` all use this behavior.

The sync/optimize dialog is **global**: `stores/librarySync.ts` owns the
`library:sync-started|progress|finished` subscriptions and the 1.5s completion
dismissal, and `App.vue` renders `SyncProgressDialog` outside `KeepAlive`. Page
switches therefore cannot strand a teleported modal or lose `syncType`; the
user-triggered actions settle in `finally` even if a finish event is lost.

`SearchView` uses the same invalidation flow in deferred mode: a library change
marks its results stale but does not replace them while the user is reading. The
stale set refreshes silently when the cached view is activated again, or when the
refresh button is pressed. Refresh bypasses typing debounce, keeps the existing
results visible, and supersedes any pending older request.

`HomeOverview` also uses `useLibrarySync` to silently reload its listening
carousels after library mutations. This prevents a cached home track from
linking to an album ID that was removed after a metadata edit.

Album and playlist detail pages use the same invalidation flow so their cached
headers and membership cannot outlive metadata changes. This is essential for
smart playlists, whose rules can add or remove a track after its metadata is
edited. Home Analytics silently refreshes its hydrated top-track DTOs and
summary data, and Playlists refreshes mosaic-preview tracks even when playlist
membership itself did not change.

When `mobile-library-sync:updated` reports a completed plan, the same cached
view invalidation runs. Mobile playlist reconciliation can change the desktop
playlist database before that plan completes, so the playlists store reloads
for the sidebar and list while playlist detail and mosaic data refresh through
`useLibrarySync`.

### Favorite-only invalidation

`library:favorite-changed` updates the favorites store and matching player track
data without refreshing Home, Search, or library browse/detail queries.
`useLibrarySync` consumers opt into favorite invalidation using a version getter
and relevance predicate. The same 50ms debounce and KeepAlive lifecycle apply;
metadata refresh takes precedence when both kinds are pending. Async refreshes
are serialized, with changes during a request coalesced into one pending follow-up.
Pending timers and event subscriptions are removed on unmount.

Only Favorites and live smart playlists containing an `is_favorite` rule
(including nested groups) refresh membership. The playlist grid refreshes only
affected mosaics without custom artwork. Playlist-specific request/version guards
reject superseded responses. Playlist themes follow their actual artwork source,
not every track-array replacement. Verification covers the favorites/player
stores, `useLibrarySync`, and both playlist views.

### Mini Player Window Lifecycle

The mini player window is **destroyed on close and recreated on open** (not just hidden). `WindowService` holds a factory function (`SetMiniWindowFactory`) that creates a fresh `WebviewWindow` each time. Closing the window does not call `e.Cancel()` on the `WindowClosing` hook, so Wails destroys the native window and frees its memory. Reopening calls the factory to create a new window. This resets all Vue/Pinia state in that webview.

Because state is reset on every open, window **position, size, and pin (always-on-top)** are persisted natively (not in Vue) to the `mini_player_state` table and restored by `WindowService.ApplyMiniState(w)` in the factory — clamped to the current screen's work area so the window never restores off-screen. The temporary mini-player Lyrics/Queue panel selection is Vue-local and resets closed on reopen. See `catalog/player` → *Geometry & Pin Persistence*.

The tray **"Show Airmedy"** action calls `WindowService.ShowCurrent()`, which reveals only the currently active window — the mini player if it is open, otherwise the main window — instead of forcing both visible at once.

## CSS Variables & Theming

TailwindCSS v4 uses a **CSS-first** `@theme` directive approach. All design tokens are CSS custom properties.

### Static Variables

```css
/* Dark theme (.dark class) */
--bg-main: #18181b
--bg-glass: rgba(35, 35, 38, 0.6)
--bg-glass-elevated: rgba(55, 55, 60, 0.4)
--bg-glass-modal: rgba(36, 36, 40, 1)
--border-glass: rgba(255, 255, 255, 0.1)
--text-main: #ffffff --text-muted: #a1a1aa
--primary: #e11d48 --accent-favorite: #ef4444

/* Black theme (.dark.black classes — OLED override) */
--bg-main: #0a0a0a
--bg-glass: rgba(25, 25, 25, 0.6)
--bg-glass-elevated: rgba(45, 45, 45, 0.4)
--bg-glass-modal: rgba(30, 30, 30, 1)

/* Light theme (default) */
--bg-main: #f4f4f5
--bg-glass: rgba(255, 255, 255, 0.7)
--bg-glass-elevated: rgba(255, 255, 255, 0.9)
--border-glass: rgba(0, 0, 0, 0.1)
--text-main: #0a0a0a --text-muted: #52525b;
```

`--primary` and its RGB/tint/foreground companion variables are updated at runtime from the persisted primary-color setting. This is independent of artwork-derived `--dynamic-*` colors.

Three `@utility` text classes derive from theme foreground, for use instead of raw
opacity on `text-muted`: `text-dim` (60%, secondary/metadata), `text-subdued` (50%,
hints), `text-dimmer` (40%, ghost/disabled).

`--primary-foreground` favors `#FFFFFF` for saturated primary accents and uses
`#18181B` only when the primary's perceived brightness is high (for example,
yellow or pastel). This keeps orange and similar accents visually cohesive
without using pure black.

`@airmedy/ui` exports `ColorPicker`, a stateless popover primitive with hue, saturation/brightness, preview, and validated `#RRGGBB` input. General Settings uses it after the six primary-color preset circles.

The Track Info Drawer keeps its Lossless quality badge on the original rose
`#E11D48`; it deliberately does not follow the user-configured primary color.

The drawer shows the row it was opened for and does not follow `currentTrack`:
switching tracks changes playback, not the open drawer. Its cover comes from the
row's own `artwork_key`; a remote row that has none asks
`CatalogService.ResolveCatalogTrackCover(trackID)` once and the player store caches
the answer per track id, so reopening the drawer needs no second call. The backend
resolves it by the row's remote identity (the cover cache's local asset, or one
re-download from the stored URL) and returns `""` when there is no cover.
`EnsureStreamableTrack` (pressing play) also warms that identity → cover mapping
before returning, with a 5 s budget and best-effort semantics, so a streamed row
has artwork in the player and the drawer without a catalogue request. The
resolver is the same `CoverIdentityAssets` adapter the player uses.

### Dynamic Variables (Artwork-Derived)

Updated via JavaScript on each track change. Declared with `@property` for CSS transition support:

```css
@property --dynamic-primary {
  syntax: "<color>";
  inherits: true;
}
@property --dynamic-surface {
  syntax: "<color>";
  inherits: true;
}
```

```javascript
// App.vue on player:theme event
root.style.setProperty("--dynamic-primary", vibrant);
root.style.setProperty("--dynamic-surface", hexToRgba(dominant, 0.15));
root.style.setProperty("--dynamic-glow", hexToRgba(vibrant, 0.4));
```

Transition: `1.5s ease-in-out` for smooth color shifts between tracks.

Detail views override `--dynamic-surface` locally on their own hero element so
the tint reflects the viewed entity, not the playing track: `DetailHero.vue`
(albums/playlists, via a `theme` prop) and `ArtistDetailView.vue` (artist, via
`GetArtistColors`). Each falls back to `var(--bg-glass)` when no colors.

## Glass-Morphism Surfaces

Glass is for **floating surfaces only** — context menus, popovers, drawers, modals,
home analysis cards. Fixed chrome (`Sidebar`,
`PlayerFooter`, `LyricsDrawer`, `QueueDrawer`) is opaque `bg-background`, split by
`border-foreground/[0.06]` hairlines: a translucent panel behind permanently moving
content costs GPU compositing on every repaint and reads as noise.

```css
/* Menus and popovers — ContextMenu, FilterDropdown */
bg-glass-elevated + backdrop-blur-xl + ring-1 ring-border-glass + transform-gpu isolate
/* Modal sheet */
bg-glass / bg-glass-modal + backdrop-blur-3xl
```

`bg-glass*` / `ring-border-glass` are Tailwind aliases mapped to the CSS variables in
`frontend/tailwind.config.js` (`@config` in `index.css` loads it) — the utilities, not
the raw `var()`, are what components use. `transform-gpu isolate` is required:
without it the blur snapshots stale content while the element animates.

Cards use lower blur with hover scale:

```css
.card:hover {
  transform: scale(1.02);
  filter: brightness(1.1);
}
```

## Layout Chrome and Typography

Measured from source — quote these from here, not from memory:

- Sidebar: resizable 180–260px, 250px default (above). The resizer handle is `w-px
  bg-foreground/[0.06]`.
- `PlayerFooter`: `h-[72px]`, `bg-background`, top border `border-foreground/[0.06]`.
  The left slot keeps the 48×48 cover thumbnail: its left click is the single
  fullscreen entry (`player.fullscreen`) and its right-click track menu is kept.
  The right control group ends with an `Info` button (`player.more_info`) that
  opens the track info drawer; there is no separate Maximize button.
- Headings are Tailwind scale, not fixed px: view hero `text-4xl font-bold
  tracking-tight` (subtitle `text-xl`), section headers `text-xl font-semibold
  tracking-tight`.
- Body text `text-sm`; metadata `text-xs`. Track row height is 56px, 36px compact
  (see Track Table).

## Main Layout Sidebar

The left sidebar in `MainLayout.vue` can be resized between 180px and 260px.
Its final width is saved when the resize drag ends and restored on the next app
load from `localStorage` key `airmedy:sidebar-width`. Missing, invalid, or
out-of-range saved values fall back to the 250px default.

Sidebar labels use a shrinking text region with `truncate`; adjacent navigation
and action icons are `flex-shrink-0`, so a narrow sidebar shows an ellipsis
without compressing or overlapping icons.

## Track Table (`TrackTable.vue`)

Virtualized list of tracks supporting reordering, sorting, and horizontal scrolling with sticky columns.

### Architecture

- **Virtualization**: Uses `vue-virtual-sortable`. Root `VirtualList` handles both vertical virtualization and horizontal scrolling.
- **Absolute Rows**: `TrackTableRow` uses `absolute inset-x-0` positioning within each virtual item container. This allows rows to span the full width of the scrollable area while maintaining high performance.
- **Scroll Sync**: The header is its own hidden-scrollbar horizontal scroll container. It is bidirectionally synced with the `VirtualList` scroll position, so its sticky `dnd` and `index` cells remain pinned while either the rows or header receives horizontal scrolling.
- **Sticky Columns**:
  - `dnd`: Sticky left (`z-10`).
  - `index`: Sticky left (`z-10`). If `dnd` is active, it offsets by 32px to stay visible next to the handle.
  - `context_menu`: Sticky right (`z-10`).
  - Sticky cells use opaque backgrounds to prevent overlapping content from being visible during scroll.

**Remote rows.** A row that is not in the library yet has no `artists` / `album`
entities, only the `raw_artist_names` / `raw_album_name` snapshots captured from
search. Every display prefers entities and falls back to the snapshot
(`getTrackDisplayArtist` in `@airmedy/utils`): the footer, full-screen player,
mini player, track table artist cell and info drawer. A row with neither shows
`library.unknown_artist`. The album cell and drawer render the snapshot as plain
text and become a link only when `album.id` exists, so a remote row can never
produce a dead `/albums/…` link.

**Columns (configurable):**

| Key            | Label        | Default visible    | Sortable | Sticky |
| -------------- | ------------ | ------------------ | -------- | ------ |
| `dnd`          | -            | (Conditional)      | No       | Left   |
| `index`        | #            | Yes                | Yes      | Left   |
| `title`        | Title        | Yes                | Yes      | No     |
| `duration`     | Duration     | Yes                | Yes      | No     |
| `artist`       | Artist       | Yes                | Yes      | No     |
| `album`        | Album        | No                 | Yes      | No     |
| `year`         | Year         | No                 | Yes      | No     |
| `genre`        | Genre        | No                 | No       | No     |
| `favorite`     | ♥            | Yes                | No       | No     |
| `play_count`   | Plays        | No                 | Yes      | No     |
| `listened_seconds` | Listening time | Feature-supplied | Yes | No |
| `disc_number`  | Disc         | No                 | Yes      | No     |
| `track_number` | Track        | No                 | Yes      | No     |
| `album_artist` | Album Artist | No                 | No       | No     |
| `context_menu` | ⋮            | Yes                | No       | Right  |

Row height: 56px (default) or 36px (compact mode), header height: 40px. Column visibility, order, and widths persisted to `localStorage`:

- `airmedy:track-table-visible`
- `airmedy:track-table-order`
- `airmedy:track-table-widths`
- `airmedy:track-table-collapsed`

For small, non-virtualized embedded lists, `autoHeight` lets the table expand to
its rows instead of creating a nested vertical scroll region. The Home analytics
"Most played tracks" table uses this mode so normal wheel/trackpad scrolling
continues through the page. It previews five tracks by default and provides an
expand/collapse control for the full 50-track analytics ranking.

## Context Menu System

**`useContextMenu()`** composable: manages position, visibility, and items for a generic `ContextMenu.vue`.

**`useTrackContextMenu()`**: builds the standard track action menu:

| Item                | Action                                       |
| ------------------- | -------------------------------------------- |
| Play Next           | `PlayerService.PlayNext(track)`              |
| Track Info          | Open track info drawer                       |
| Refresh Lyrics      | `LyricsService.FetchLyrics()`                |
| Find Lyrics         | Open `FindLyricsDialog.vue`                  |
| Add/Remove Favorite | `LibraryService.ToggleFavorite()`            |
| Add to Playlist     | Create Playlist action, divider, then playlist list |
| Go to Album         | Router navigate to `/albums/:id`             |
| Go to Artist(s)     | Submenu or direct navigate to `/artists/:id` |
| Edit Metadata       | Open `MetadataEditDialog`                    |
| Show in Explorer    | `LibraryService.ShowInExplorer()`            |

**`useGroupContextMenu()`**: used by artist, genre, and composer detail menus.
It supports Play Next, Add to Queue (skipping tracks already queued), and Add to Playlist.

`ContextMenu.vue` is rendered via `<Teleport to="body">`. It clamps against the layout viewport (`document.documentElement.clientWidth/clientHeight`) so menus stay inside the visible content area even when browser scrollbars reduce usable space. It handles viewport edge detection and keyboard navigation.
It supports one hover-open submenu level, including separators within the submenu.

### Player Footer Quick Settings

`PlayerFavoriteButton` is shared by the desktop footer and floating mini player.
It is hidden by default; Settings → Playback → Show favorite button controls
both windows and persists the choice (see [settings](../settings/README.md)).
It sits beside the footer's track information and at the right of the mini
player's track-information row, inside the hover controls. The mini variant uses
the existing glass pill tokens and retains its translucent background on hover.
It reads and toggles favorite state through `useFavoritesStore`, reflects changes
made elsewhere, uses an outlined/filled star and `aria-pressed`, and is disabled
without a track or while a toggle is pending. Only clicking the button enables
its state transition; changing tracks resets the transition immediately.

`PlayerQuickSettingsMenu.vue` opens from a right click on a non-interactive area of
the sticky player footer or fullscreen player. Artwork, track information, sliders,
buttons, tabs, and queue/lyrics panels retain their own interactions and do not open
the quick settings menu. It provides persisted toggles for prevent-sleep, active
player indicators, and crossfade, plus an EQ-profile submenu (which loads
the current profiles on open, marks the active profile, applies a chosen profile
live, and links to the EQ section at `/settings/playback?section=equalizer`), and
an option at the end to open general playback settings. When either settings
link is selected from fullscreen player, it returns the player to sticky mode
before navigating.

`FullScreenPlayer.vue` listens for `Escape` while the player mode is fullscreen and
returns the player to sticky mode. Its window key listener is removed on unmount.

## Modal & Dialog System

Common dialogs are consolidated under the **`Modal.vue`** primitive. It provides synchronized transitions, standard backdrop behavior, and consistent header styling.

| Dialog                | Purpose                                      |
| --------------------- | -------------------------------------------- |
| `FindLyricsDialog`    | Manual lyrics search and selection           |
| `SyncProgressDialog`  | Library sync/optimize status; rendered globally by `App.vue`, state in `stores/librarySync.ts` |
| `MetadataEditDialog`  | Manual tag and artwork editing               |
| `ConfirmDialog`       | Generic confirmation for destructive actions |

`MobileLibrarySyncView` uses `Modal` for a transient insufficient-storage
alert. It accepts the runtime payload from both initial `GetStatus` and
`mobile-library-sync:updated`, stops active polling, hides the superseded
plan's stale progress, and keeps dismissal as UI-only state.

## Chip Input (`components/settings/DelimiterInput.vue`)

Reusable tag/chip editor for the Library tab's tag-delimiter settings. Renders each delimiter as
a removable chip plus an add input. `v-model` is `string[]`; emits `update:modelValue`. Enforces
inline validation (trim, reject empty/duplicate, max 5 chars), allows removing the last chip
(empty list = splitting disabled), and supports Backspace-on-empty to delete the last chip. A
`color` prop (`neutral` default | `primary` | `success` | `warning` | `danger`) themes the chips.

## Settings Panels

### Library Settings (`components/settings/LibrarySettings.vue`)

Owns watched-folder management, tag delimiters, artist aliases, and Library
Analysis controls.
The Library Analysis section contains:

- An enable switch.
- A live `analysis:progress` status line.
- An `Analyzed x/y tracks (a%)` line, where `x` includes only tracks whose required analysis components completed successfully and `y` includes failures.
- Failed-track retry and virtual-list dialog actions, visible only while Library Sync and Optimize Search are idle.
- A worker-count slider when more than one worker is available.

`LibrarySettings.vue` subscribes to `analysis:progress` on mount, stores the
returned off-function, and also issues an immediate `AnalysisService.GetProgress()`
fetch so the panel starts from the current snapshot instead of waiting for the
next event. A `receivedLiveEvent` guard prevents a slower initial IPC response
from overwriting newer event-driven state.

The worker-count slider uses a "live while dragging, persist on release"
pattern: `workerCountLive` updates during drag, but the store action only fires
on `mouseup` / `touchend`, avoiding backend writes on every drag frame.

`components/settings/ArtistAliasSettings.vue` edits `artist_aliases`. It lists
`alias → canonical` with `merge`/`manual` evidence, toggles `enabled`, deletes only
manual pairs, and rejects empty, self-referencing and duplicate pairs. Reads go
through `LibraryService.ListArtistAliases`; mutations use the matching
`AddArtistAlias` / `RemoveArtistAlias` / `SetArtistAliasEnabled` bindings. No
restart is needed: every matcher reads the table on each lookup.

### Download Settings (`components/settings/DownloadSettings.vue`)

Owns the download folder/quality/naming switches, the stream-cache size and
quality, and the content switches. Its **remove duplicate cache** row is a
two-step action: `ScanDuplicateCache` opens `ConfirmDialog` with the report
(“would delete N entries, about X”), and only the confirm calls
`CleanDuplicateCache`. The button is disabled while either call runs; the result
(or a skip count) renders inline under the button. Nothing is deleted on cancel.

### Playback Settings (`components/settings/PlaybackSettings.vue`)

Now contains the EQ panel, prevent-sleep toggle, and Volume Normalization
controls. Library Analysis controls were moved out to `LibrarySettings.vue`; the
playback panel only retains the dependency hint
(`settings.library_analysis.requires_enable`) when normalization is unavailable
because analysis is off.

### About Settings (`components/settings/AboutSettings.vue`)

The application icon uses a rounded wrapper with a regular `box-shadow`, rather
than `filter: drop-shadow()`. This avoids an intermittent gray compositing
surface rendered by the desktop webview when the About panel mounts.

The EQ section is identified by `#equalizer`; `SettingsView` recognizes the
`section=equalizer` query on the Playback route and scrolls that section into view.

## UI Primitives (`@airmedy/ui`)

### MarqueeText (`packages/ui/src/MarqueeText.vue`)

Overflowing text scrolls left at 20px/s, resting for three seconds whenever the
start of the text returns to the left edge, including the initial display. An
inert, aria-hidden copy follows with a 32px gap; each loop travels the text width
plus that gap so the seam is continuous. Changing text or resizing remeasures
and restarts the animation. Reduced-motion preferences disable scrolling.
The optional `fade` prop softens the last 16px of overflowing text; fitting text
remains unmasked. Desktop footer and mini-player titles and artist rows enable
it beside the favorite button; both rows use the same scrolling behavior.

### Slider (`packages/ui/src/slider/Slider.vue`)

Props: `modelValue`, `min`, `max`, `step`, `class`, `scrollable`.

`scrollable` (default `false`) — enables mouse wheel to increment/decrement by one `step`. Use only on volume sliders; seek bar and other sliders must leave it unset to avoid hijacking page scroll. Currently enabled on: `PlayerVolumeControl.vue`, `PlayerFooter.vue` (volume only), `MiniPlayerFloating.vue` (volume popup), `remote/PlayerControls.vue`.

### Checkbox (`packages/ui/src/checkbox/Checkbox.vue`)

Props: `checked: boolean`, `variant?: 'outlined' | 'contained'`. Emits `update:checked`. Purely
presentational (no internal click handler) — pair with a wrapping `<label>` that toggles state
on click, e.g. `SmartPlaylistDialog.vue` (limit toggle) and `FindLyricsDialog.vue` (save-file
toggle).

### Tooltip (`packages/ui/src/tooltip/Tooltip.vue`)

Props: `text: string`. Wraps a default slot trigger in a `relative inline-flex group` span; a
`absolute`-positioned popup (card-styled, positioned above the trigger) fades in on
`group-hover`. CSS-only, no JS positioning — used where a hover explanation is needed on a small
element (e.g. the info icon next to `FindLyricsDialog.vue`'s save-file checkbox). Native `title`
attributes are the fallback convention elsewhere in the app (e.g. `RemoteServerSettings.vue`)
but do not render reliably inside the Wails webview for icon components, so prefer `Tooltip` for
new hover explanations.

### TabSwitcher (`packages/ui/src/TabSwitcher.vue`)

Props: `options`, `modelValue`, `mandatory?`, `variant?: 'icon' | 'label'`.
The default icon mode uses fixed-size buttons. Label mode measures the active
button and moves/resizes the slider to match it; a `ResizeObserver` keeps that
measurement current and is disconnected on unmount.

## Home Analytics

`HomeView` owns the Overview/Analytics tab selection and delegates to
`components/home/HomeOverview.vue` and `HomeAnalysis.vue`. Analytics is split
into a Desktop Library section, loaded with `AnalyticsService.GetLibraryInsights`
and its own range, and a Listening History section, loaded with
`GetListeningInsights(range, sourceDeviceID)`. Their requests are cancellable
and independent. The device selector defaults to all sources and offers this
desktop plus every currently trusted mobile device; it applies only to Listening
History. Library Growth, library totals, and Audio Quality remain desktop-library data.
It also shows a Playback Outcomes donut for the selected range, splitting
completed, skipped, and stopped attempts; the three slices total 100% and the
card remains unavailable until at least one playback attempt has ended. The
same row includes a one-column Average Session card, calculated from actual
audio-running seconds per finalized playback attempt.
Every donut's adjacent breakdown is sorted by value descending. Genre
breakdowns place the aggregate `Other` entry last regardless of its value.
Library growth is an SVG ECharts area chart with a fading primary-color gradient
inside its chart; the Library Growth and Streak cards themselves intentionally
do not inherit the current track's artwork surface color.
7D and 30D use daily points, while All uses yearly points. The total-time card
shares its row with a one-column current listening-streak card; streak is
independent of the selected range and is based on local calendar days. Its warm
flame treatment uses a decorative glow and watermark with a hover-only halo;
these visuals are hidden from assistive technology and their transitions are
disabled for `prefers-reduced-motion`. Top tracks are hydrated through
`LibraryService.GetTracksByIDs` and shown in the virtualized `TrackTable` with
period-specific `play_count` and the feature-supplied `listened_seconds` column.
The queue preserves the analytics rank (play count descending, then listened
seconds, then title) rather than the library-wide play count returned by track hydration. A null or partial response is normalized
to empty insight fields so the full analytics layout remains visible; each card
renders its own placeholder when its data is unavailable. Charts use
SVG-rendered `vue-echarts` components.

## Interactive Polish

- **Auto-scroll to Active**: `TrackTable.vue` and `QueueDrawer.vue` automatically scroll to the currently playing track when opened or when the track changes. Uses a 100ms delay to ensure layout stability.
- **Path Morphing**: Play/Pause buttons in `PlayerFooter`, `PlayerPlaybackControls`, and `MiniPlayer` use SVG path morphing for Apple Music-style fluid transitions.
- **Tactile Feedback**: Interactive buttons use a `scale-95` active state for a "pressed" feel.
- **Glass-Morphism**: Surfaces use `var(--bg-glass)` with `backdrop-filter: blur(30px)`.
- **Lyrics lifecycle**: `stores/player.ts` tracks `lyrics_request_id` from `player:status` and applies same-track `player:lyrics` updates whose request ID is equal to or newer than the latest observed ID. While loading, it polls the backend's retained `GetCurrentLyrics` lifecycle snapshot every 250 ms, with a 36-second failsafe, so a missed first terminal event cannot leave the UI loading indefinitely. A matching error ends loading without clearing an already shown lyric.

### Development Tools Overlay

`DevToolsOverlay.vue` is mounted by `App.vue` only when `import.meta.env.DEV` is true (and never
in the mini-player window). Its glass button invokes Wails `Window.OpenDevTools()` for the current
webview and supports pointer dragging anywhere within the viewport for the current session. The
overlay is not rendered in production builds.

## Track Table (`TrackTable.vue`)


| Composable              | Purpose                                                 |
| ----------------------- | ------------------------------------------------------- |
| `useContextMenu`        | Generic context menu state manager                      |
| `useTrackContextMenu`   | Track-specific menu item builder                        |
| `useGroupContextMenu`   | Artist/genre/composer menu (Play Next, Add to Queue, Add to Playlist) |
| `useAddToPlaylistMenu`  | Shared Create Playlist submenu prefix                   |
| `useCreatePlaylistWithTracks` | Global create-then-add-tracks dialog state        |
| `useTrackTableSettings` | Column config with localStorage persistence             |
| `useLyrics`             | LRC parser for synced/plain view                        |
| `useKeyboardShortcut`   | Global key binding registration                         |
| `useRestoreScroll`      | Scroll position restore on keep-alive activation        |
| `useLibraryUpdates`     | Reactive array sync on library:track-updated events     |

## Mini Player Glass Panel

The mini player controls sit over a CSS glassmorphism panel (`.glass-panel` in `MiniPlayerFloating.vue`), not a rendered artwork copy:

- Full-width layer anchored to the bottom, 300px tall.
- `backdrop-filter: blur(24px)` blurs the artwork directly behind it; a `linear-gradient` dark tint sits on top.
- `mask-image` (bottom→top) fades the blur out: full strength for the bottom 25%, gone by the top.
- GPU-compositing hints (`transform: translateZ(0)`, `will-change`, `backface-visibility: hidden`, `isolation: isolate`) force a dedicated layer to avoid `backdrop-filter` repaint flicker on macOS.

## Internationalization

- **Frontend**: 12 locale JSON files in `frontend/src/locales/` managed via `vue-i18n`. `i18n.locale` is set dynamically from `appStore.language`. No page reload needed.
- **Backend**: Native application and system tray menus are localized via a dedicated Go `i18n.Service` in `internal/app/i18n`. 
  - Backend locales are stored in `internal/app/i18n/locales/` and embedded via `go:embed`.
  - When the frontend language changes, it emits a `language:changed` Wails event.
  - The backend listens for this event and dynamically rebuilds/updates the native menus on the main thread.

## Performance Notes

- `vue-virtual-sortable` renders only visible rows in track lists (56px or 36px each).
- Views are lazy-loaded (dynamic `import()` in router) — only the home view loads eagerly.
- Search is debounced 300ms in `stores/search.ts`; cloud search debounces the same way and fetches 50 merged rows per page.
- Cloud search source chips and cross-source tie-breaks follow the order saved in Settings → Search sources (`catalog_source_order`). A source can also be switched off there (`catalog_disabled_sources`): its chip disappears and searches skip it, while its row stays in place for re-enabling. A plugin-level disable removes the source from the registry instead; re-enabling then appends it alphabetically. A source's own ranking is unchanged. When every source is off, cloud search shows the actionable `settings.all_sources_disabled` state instead of an error dialog.
- Track and album results in `SearchView` expose their shared context menus on right-click, matching the actions available on other track and album surfaces.
- Artwork requests use variants (`_sm`, `_md`) sized appropriately for each context.
- Fullscreen `PlayerArtwork` can stack outgoing and incoming covers for an automatic audio crossfade; `requestAnimationFrame` applies equal-power `cos(t*pi/2)`/`sin(t*pi/2)` opacity weights over the backend-provided effective fade duration, using `plus-lighter` compositing. Its maximum size is explicitly set by `FullScreenPlayer`: `22rem` without a right column and `20rem` when queue or lyrics is open. Player bars and mini-player artwork do not blend.
- The fullscreen artwork is a cover/vinyl toggle, not a track-info link (info lives in the footer's Info button): hovering shifts the cover left to peek a CSS-drawn record; clicking switches to the spinning disc (cover thumbnail as its label), clicking again returns. `Enter`/`Space` do the same when focused. The mode survives track changes but resets on leaving fullscreen. Cover and disc share `--fullscreen-artwork-size`, and the stage keeps that size in vinyl mode so switching does not move the rows below it. The disc button is fixed-size and clickable; the spin uses `animation-play-state: paused` so pausing freezes the current angle instead of resetting it, and `prefers-reduced-motion` disables the animation entirely.
- Fullscreen lyrics use `PlayerLyricsPanel` when `appStore.highContrastLyrics` is on (glass surface and header) and `ImmersiveLyricsPanel` when off (transparent, headerless content over the artwork background). Both delegate lyric parsing, loading, seek, and scrolling to `PlayerLyrics`; `LyricsDrawer` is unaffected. Fullscreen panels keep their lyrics components and GPU renderer alive through the closing transition, then unmount after leave completes; reopening during leave cancels cleanup.
- `MiniPlayerLyrics`, `LyricsDrawer`, and fullscreen `SyncedLyricsView` own their respective layouts and scrolling. All use `useLyrics` for parsing and `KaraokeText` for Enhanced LRC word sweeps driven by interpolated playback position; ordinary lyrics retain line highlighting. See the [lyrics timing contract](../lyrics/README.md#enhanced-lrc).
- `SyncedLyricsView` renders text and effects through a lazy PixiJS WebGL canvas, retaining transparent DOM text for wrapping, native scrolling and accessible seek targets. Before the first GPU frame, and after WebGL failure, the DOM fallback applies the same line opacity and blur so opening the panel does not flash every line at full emphasis. Visible GPU rows use blur and karaoke masks; offscreen textures are released. See the [fullscreen rendering lifecycle](../lyrics/README.md#immersive-fullscreen-rendering).
- `shallowRef` used for large reactive arrays (queue, tracks, albums).
- Column widths cached in localStorage to avoid recalculation.
- Mini player glass panel uses `backdrop-filter` on a GPU-composited layer (no rendered artwork copy).

### Fullscreen romanization

Fullscreen, mini-player, and drawer lyric panels share the persisted
`romanization_enabled` availability setting and the same session-only
romanization preference. Disabling availability hides every control and
converted line immediately, then resets the session preference.
`useRomanization` sends only parsed primary lines to `LyricsService`, keeps
cancellable requests and generation guards scoped to the mounted surface, and
passes secondary strings separately to synced/plain views. `stores/romanization`
holds the backend-owned, app-lifetime preference, so it synchronizes between
the main and mini-player webviews without surviving an app restart. The
mini-player bar keeps its on/off icon control with `aria-pressed`; loading and
conversion errors do not change it, and toggling off and on retries a failed
conversion. The fullscreen toolbar and the drawer both host the same three-way
radio — `none` / `translation` / `romanization` — rendered by
`components/lyrics/LyricsSecondaryControl.vue` and driven by
`useLyricsSecondary`; the fullscreen one is teleported into
`#fullscreen-lyrics-actions`, whose box sizes to the control. The choice is
persisted as `app_settings.lyrics_secondary_mode`; an option the track cannot
satisfy (no translation, unsupported script) is disabled with a tooltip and
renders no secondary line without overwriting the stored choice. Only choosing
`romanization` enables the session conversion. The control appears once the track
can satisfy at least one option and hides for a track that supports neither.
Synced browse mode survives
secondary text changes; auto-follow remeasures only when following playback.
See [lyrics contracts](../lyrics/README.md#offline-fullscreen-romanization) for
language defaults, fallback behavior and memory ownership.
