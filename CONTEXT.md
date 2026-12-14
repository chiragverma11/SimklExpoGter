# PROJECT CONTEXT

Living context file for AI agents working on this fork. Read this first, then
update it whenever a decision changes. Last updated: 2026-12-13.

## What this project is

Fork of `smyhlin/SimklExpoGter` at `chiragverma11/SimklExpoGter`. Go/Wails/Svelte
desktop app with a headless CLI and a dependency-free TUI. Exports and backs up
Simkl data, with OS-level recurring backups.

Modes and shared layers:

- GUI (`frontend/src/`), CLI (`internal/cli`), TUI (`internal/tui`) all call
  `internal/appsvc`.
- Export planning/writing: `internal/exporter`.
- Simkl API: `internal/simkl`.
- Settings: `internal/config`.
- Scheduling: `internal/scheduler` (systemd user timer on Linux, Task Scheduler
  on Windows).

## Environment facts

- Fork is origin; `smyhlin/SimklExpoGter` is upstream.
- Current release baseline: `v0.1.2`.
- Fedora host. Linux GUI build needs Go 1.25.5, not the globally exported 1.27.5:
  ```bash
  GOROOT="$HOME/.local/share/mise/installs/go/1.25.5" \
  PATH="$HOME/.local/share/mise/installs/go/1.25.5/bin:$PATH" \
  ./build.sh linux
  ```
  Wails v2.11.0 fails under Go 1.27 (`internal error: package ... without
  types`). Long-term fix: upgrade Wails to v2.17.1.
- Wails' internal `go mod tidy` can re-add a blank line in `go.mod` between
  require blocks. Revert it if it appears; keep the tree clean.
- `export/` is untracked local backup data. Do not commit it.

## Locked decisions

### Auth

- Simkl **AUTH V2 device flow only**. `POST /oauth2/device`, poll
  `POST /oauth2/token`, scope `media:read`.
- App registration type: "Mobile, desktop & browser apps" (public client ID,
  no client secret).
- Client ID resolution order: saved setting → bundled `DefaultClientID` →
  `SIMKL_CLIENT_ID` env var.
- `DefaultClientID` stays empty until a real public client ID exists.
- AUTH V1 (PIN / OAuth redirect / `urn:ietf:wg:oauth:2.0:oob`) is retired and
  must not come back. Legacy tokens require reconnecting.
- Access token lives 7 days; refresh token 180 days and slides on refresh.

### Export shape

- Two profiles: `standard` (current rich wrapped output) and `simkl`
  (Simkl-compatible).
- Standard profile keeps: wrapper (`exportedAt`, `counts`, `request`,
  `activities`, `items`), episode `runtime`, episode `ids.tvdb_id`, and
  `next_to_watch_info`.
- `simkl` profile:
  - Top level exactly `{ "movies": [], "shows": [], "anime": [] }`.
  - No `exportedAt` / `counts` / `request` / `activities` / `items` wrapper.
  - Episode objects only `{ "number": ..., "watched_at": ... }` (no runtime,
    no `ids.tvdb_id`).
  - No `next_to_watch_info`.
  - Request params: `extended=full`, `include_all_episodes=original`,
    `allow_rewatch=yes`, `episode_watched_at=yes`, `memos=yes`.
  - JSON only, single file.
  - Written to `<exportDirectory>/SimklBackup/watchlists.json`, mirroring the
    official Simkl backup layout.
  - **Honors type/status/date filters.** A filtered compat export is not a full
    restore. Emit a warning when `types`, `statuses`, or `dateFrom` are set.
- Custom lists and favorites are **deferred** (Phase 2). Official backup also
  ships `list-*.json` files with list metadata and item positions.

### Defaults (non-compat)

- `include_all_episodes`: **`original`** (was `yes`).
- `allow_rewatch`: **on** (was off).
- Rich standard metadata stays on by default (`episodeRuntime`,
  `episodeTvdbId`, `nextToWatchInfo`).

## Evidence behind the defaults

Official Simkl backup vs an app export with `yes` + rewatch on:

- Simkl: 767 movie rows (765 unique), 199 shows, 689 anime, 1,655 total.
- App: 776 movie rows (774 unique), 199 shows, 689 anime, 1,664 total.
- Extra 9 movies were added 2026-12-12, after the official backup. Both files
  contain the same 2 rewatch duplicate rows.
- Shared items and values match; only post-backup updates differ.

Episodes:

- Official shows 788 rows vs app 2,123 (`yes`); official anime 9,382 vs app
  9,528 (`yes`).
- Shared episode `watched_at` timestamps match 100%.
- App extras: 1,333 show rows + 146 anime rows have `watched_at` equal to the
  parent `last_watched_at` — synthetic rows created by `include_all_episodes=yes`.
  The remaining 2 show rows are real newer `The Good Doctor` S03E16/E17.
- App real show rows = 2,123 − 1,333 = 790 = official 788 + 2 new episodes.
  Anime = 9,528 − 146 = 9,382 exactly. This is why `original` is the default.
- Official backup has fewer episode rows than `watched_episodes_count` for
  64 shows and 13 anime — exactly `original` behavior.
- `seasons` present: 29 shows official vs 92 app (`yes`); anime 514 vs 517.

`include_all_episodes` semantics:

- `no` — skip completed/dropped episode lists entirely; counts only.
- `original` — load real recorded episodes for completed/dropped; no padding.
- `yes` — pad missing rows up to `watched_episodes_count`, using the item's
  `last_watched_at`. Produces approximate dates; not extra watch history.

`allow_rewatch=yes` is read-only on `GET /sync/all-items`. PRO/VIP only; free
accounts get a silent no-op that still costs a rate-limit slot. Official backup
includes rewatch rows, so it is on by default. Rows are distinguished by
`rewatch_id`.

## Roadmap

### Phase 1 — Simkl-compatible profile + defaults (done)

1. Added `Profile` (`standard`/`simkl`) to `exporter.Request`.
2. Added shared `appsvc.DefaultExportRequest()`.
3. `normalizeRequest`: defaults `standard` and `include_all_episodes=original`;
   compat mode pins the exact official field set and output shape.
4. `RunExport`: compat mode writes `SimklBackup/watchlists.json` with bare shape.
5. CLI: `--profile`, `--episode-runtime`, `--episode-tvdb-id`; new defaults.
6. GUI: profile selector in Easy + Advanced export; compat locks
   format/grouping/field options; schedule profile selector in Settings.
7. TUI + scheduler: profile persisted in settings/schedule; TUI easy export
   uses `DefaultExportRequest()`; `schedule enable --profile simkl` works.
8. Tests: bare top-level keys, episode field set, defaults, filtered warning.
9. Validated against the official backup (see results below).

Validation result for a real `--profile simkl` export:

- Top-level keys exactly `movies`, `shows`, `anime`; no wrapper.
- Item keys identical to the official backup (no `next_to_watch_info`).
- Episode keys exactly `number`, `watched_at`.
- Rows: shows 790 vs official 788 (the 2 new `The Good Doctor` episodes),
  anime 9,382 vs 9,382 exact.
- Rewatch rows: 2 in both.
- 9 extra movies, all added 2026-12-12 after the official backup.
- Other shared diffs are Simkl catalog metadata refreshes (poster, tmdb ID,
  episode counts), not export-shape problems.

### Phase 2 — custom lists / favorites (later)

- Export each custom list as `list-*.json` alongside `watchlists.json`, with
  metadata and item positions. Needs account/user lookup. PRO/VIP caveats.

### Phase 3 — playback + account/profile (later)

- Paused playback sessions via `/sync/playback/{type}` as an optional
  standard-mode sidecar (not part of official `watchlists.json`).
- Account/profile settings via `/users/settings`; also used to detect PRO/VIP
  before requesting rewatch data.

## Validation commands

```bash
go test ./...
./build.sh check
./build.sh linux-cli
cd frontend && npm run check && npm run build
```

For scheduler changes, also run the `schedule enable` example from `AGENTS.md`
and inspect the systemd user timer.

## Useful local files

- `export/SimklBackup/watchlists.json` — official backup snapshot (untracked).
- `export/SimklBackup/list-favorite-*.json` — official list/favorite data.
- `export/SimklExpoGter-Backup/*.json` — app export used for comparison.
