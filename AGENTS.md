# AGENTS.md

## Purpose

This repository is a Windows-first portable tech news display app.

The product goal is:

1. Build once
2. Produce a portable Windows release folder with `TechNewsDisplay.exe`
3. Double-click the exe
4. Open the LAN URL on an old iPhone/tablet
5. Leave it running like an appliance

Do not optimize this project for a developer-centric workflow. The daily user experience must stay double-clickable and runtime-light.

## Stack

- Go backend
- Plain embedded HTML/CSS/JS frontend
- No Node runtime required for normal use
- No database
- No installer
- No Docker

## Core Architecture

- `main.go`
  Starts the app, resolves config/data paths, opens the listener, and launches the local status/settings page.

- `app.go`
  App wiring, HTTP routes, refresh loop, embedded asset serving, article/status endpoints.

- `fetch.go`
  Feed fetching, RSS/Atom parsing, image discovery, freshness selection.

- `filter.go`
  Aggressive tech-only filtering and content mode behavior.

- `config.go`
  Config model, defaults, validation, normalization, atomic config save.

- `cache.go`
  Disk cache load/save for the last successful article set.

- `settings_api.go`
  Local-only settings APIs for source management, hidden stories, and filter mode changes.

- `web/index.html`
  Device-facing fullscreen display UI served at `/`.

- `web/status.html`
  Local-only settings/status UI served at `/status`.

- `web/assets/app.css`, `web/assets/app.js`
  Device display frontend assets.

- `web/assets/status.css`, `web/assets/status.js`
  Local settings frontend assets.

## Product Rules

- The device-facing page at `/` must stay clean and fullscreen.
- The local settings page at `/status` must remain loopback-only.
- The server must bind to `0.0.0.0` by default so LAN devices can connect.
- The app must keep working from a portable folder next to `config.json` and `data\`.
- Cache and logs should stay on local disk only.
- Refresh failures must degrade gracefully to cached content.
- One broken source must not take down the whole app.

## UX Guardrails

- Do not add React, Electron, Tauri, or a required Node runtime.
- Do not turn the app into a multi-step launch flow.
- Do not add login, cloud sync, telemetry, or admin complexity.
- Do not expose `/status` or settings mutation endpoints to LAN clients.
- Do not clutter the device display with desktop-style controls.
- Prefer readability on small/older devices over dense desktop layouts.

## Design Direction

Current visual direction:

- Dark mode only
- Neutral graphite background
- Flat smoked-glass panels
- Strong orange accents
- High contrast
- Minimal chrome on the device-facing page

If redesigning:

- Keep the display page visually calm and glanceable
- Keep the status/settings page more information-dense, but still visually consistent
- Avoid muddy warm browns, purple gradients, or generic dashboard styling

## Build And Release

- Release build script: `build-release.bat`
- Output folder: `release\portable`
- Expected release contents:
  - `TechNewsDisplay.exe`
  - `config.json`
  - `README.md`
  - `data\`

The executable is built with embedded frontend assets, so frontend changes require rebuilding the exe.

## Config Notes

`config.json` is the source of truth.

Important config behaviors:

- Built-in sources have stable IDs
- Custom sources are persisted back into `config.json`
- `contentMode` supports `strict` and `balanced`
- Hidden stories are exact URLs in `hiddenArticleURLs`
- Existing hand-edited allow/block term lists should continue to work

When changing config behavior:

- Preserve backward compatibility for existing configs where practical
- Normalize missing defaults on load
- Validate before saving
- Save atomically

## Local-Only Security Model

These must remain loopback-only:

- `/status`
- `/api/refresh`
- `/api/quit`
- `/api/settings`
- all `/api/settings/*` mutation endpoints

Do not weaken this without a strong product reason.

## Filtering Rules

The app is intentionally conservative.

- Politics, regulation, legal/government, election, and culture-war content should stay aggressively blocked by default
- `balanced` mode may loosen softer exclusions, but it should still block political/regulatory content
- If a story is ambiguous, bias toward exclusion

## Editing Guidance For Future Agents

- Prefer small, robust changes over big dependency additions
- Preserve portability first
- Preserve one-click Windows behavior first
- When editing frontend assets, remember they are embedded and require rebuild
- When changing cached article handling, keep startup fast and resilient
- When changing source management, keep built-in vs custom behavior clear

## Testing Checklist

After meaningful changes, verify as much of this as the environment allows:

1. App still serves `/` and `/status`
2. `/status` is blocked from non-loopback requests
3. Source toggles persist to `config.json`
4. Custom source add/test/delete still works
5. Hidden story hide/unhide still works
6. Cached stories still load on startup
7. Display page still auto-rotates
8. Device page still auto-reloads hourly
9. Release build still outputs the portable folder layout

## If Go Is Missing

This workspace may not always have Go installed. If you cannot run the build locally:

- still make the code changes
- sanity-check JSON/HTML/CSS/JS where possible
- be explicit that the exe was not rebuilt in the current environment
