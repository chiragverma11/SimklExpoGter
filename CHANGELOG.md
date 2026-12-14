# Changelog

All notable changes to this project will be documented in this file.

## [Unreleased]

### Changed

- Migrated Simkl authentication to AUTH V2 only. Login now uses the OAuth 2.0
  device flow (`/oauth2/device`, `/oauth2/token`), stores a 7-day access token
  plus a sliding 180-day refresh token, refreshes automatically, and revokes the
  grant on logout.
- Removed Simkl AUTH V1 PIN and OAuth code exchange commands (`auth exchange`,
  `auth oauth-url`). Existing V1 tokens must be replaced by running
  `auth login` again. CLI/TUI device login and the GUI device login now share
  the same service flow.
- Removed the Simkl client secret from settings; AUTH V2 device clients use only
  the public client ID.
- Every Simkl request now sends the required `app-name`, `app-version` and
  `User-Agent`, with the app version injected at build time.
- Exports request `include_all_episodes`, `episode_runtime` and
  `episode_tvdb_id`, and fall back to a lighter episode payload or split
  requests when Simkl returns a `max_items` error.
- Added `--include-all-episodes` and `--allow-rewatch` CLI flags plus matching
  Advanced Export controls in the GUI.
- Defaults now favor faithful backups: `include_all_episodes=original` (real
  episode dates only) and `allow_rewatch=true` (matching Simkl's official
  backup).
- Compact CSV now includes episode title, runtime, TVDB ID and
  `next_to_watch_info` columns.

### Added

- `--profile simkl` (CLI, GUI, TUI, scheduler) writes an official-style
  `SimklBackup/watchlists.json` with the bare `{movies, shows, anime}` shape,
  minimal episode objects, and no next-watch/episode metadata.
- `--episode-runtime` and `--episode-tvdb-id` CLI flags so standard-profile
  episode metadata can be controlled explicitly.
- Filtered Simkl-compatible exports emit a warning because missing arrays mean
  "not exported", not "empty watchlist".

- Cross-process refresh-token lock so the GUI, CLI and scheduled runner do not
  invalidate each other's access tokens.
- Optional `SIMKL_CLIENT_ID` build/runtime client ID override.

## [0.1.0] - First public release

### Added

- Added Windows GUI release asset generation to the Linux release build flow.
- Cross-platform app structure with GUI, CLI and TUI modes.
- Linux GUI build support through Wails.
- Linux CLI/TUI-only build support with `go build -tags cli`.
- Windows CLI/TUI-only build support.
- Automatic Linux fallback to TUI when no GUI display is available.
- Dependency-free full-screen terminal dashboard for SSH/tmux/headless usage.
- Simkl PIN login for CLI/TUI/headless authentication.
- Legacy OAuth commands kept for advanced registered redirect URI use.
- Local CSV/JSON backup export.
- `csv`, `json` and `both` output modes.
- `all` and `compact` field modes.
- Shows/movies/anime content filters.
- Episode files, memos, next-watch info and episode watched-at timestamps.
- Activity-aware incremental export support.
- Google Drive backup upload support.
- Telegram bot backup upload support.
- Encrypted settings backup import/export.
- Windows Task Scheduler recurring backup support.
- Linux systemd user timer recurring backup support.
- Linux automatic user lingering setup for scheduled backups after logout/boot.
- Stale-backup guard for scheduled runs with `12h`, `24h`, `3d`, `1w` thresholds.
- Scheduler status reporting for installed state, next run, last run and last result.
- Linux timer wrapper script to avoid fragile `ExecStart` argument quoting.
- Linux timer first-start hardening to avoid surprise persistent catch-up jobs during setup.
- Bootstrap scripts for Linux and Windows.
- Build scripts for Linux, Windows and PowerShell.
- Debian package layout.
- Arch package layout.
- AppDir/AppImage preparation.
- Project documentation for build, TUI and scheduling workflows.
- `AGENTS.md` for AI coding agents and maintainer instructions.
- GitHub issue templates, pull request template and CI workflow.

### Changed

- Reworked the project from a Windows-only GUI app into a cross-platform backup/export tool.
- Standardized bootstrap scripts under `scripts/`.
- Removed root bootstrap wrapper duplicates.
- Made Arch/EndeavourOS bootstrap safer by avoiding full system upgrades unless `--system-upgrade` is explicitly used.
- Reworked CLI routing and help output.
- Reworked TUI from repeated line-menu output into an alternate-screen dashboard.
- Reworked recurring scheduling through a shared app service layer.
- Updated README for first public release usage.

### Fixed

- Fixed Windows TUI stair-step layout by keeping newline auto-return enabled while using VT escape processing.
- Fixed Windows TUI rendering raw ANSI escape sequences by enabling console virtual terminal processing and falling back to plain text when unavailable.
- Fixed Simkl CLI/TUI auth failure caused by invalid OAuth redirect URI.
- Fixed frontend/Wails type mismatch around schedule settings.
- Fixed stale scheduler unit test expectations.
- Fixed Linux systemd timer setup failure caused by `enable --now` and immediate persistent catch-up.
- Fixed fragile systemd `ExecStart` quoting by generating a wrapper script.
- Fixed recurring backup duplicate-risk through scheduled stale guard.
- Fixed Linux no-GUI behavior by falling back to terminal UI.
- Fixed noisy TUI scrollback behavior.
