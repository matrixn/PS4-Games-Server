# Changelog

## 0.2.86

- Replaced `internal/server/ui/playarr-icon.png` with a clean-cropped **transparent RGBA** version of the Sarmizegetusa Draco Hybrid logo (outer dark background & concentric rings removed, emblem enlarged to ~96% fill).
- Enlarged logo display without the clipping square frame in header (`.brand-icon`: `48×48` transparent with soft cyan/shadow drop-shadow) and login card (`.auth-icon`: `128×128`).

## 0.2.85

- Fix `SOURCE_MAP.md` alphabetical ordering for `internal/server/torbox.go` so `go run ./tools/source-map.go -check` passes in CI.

## 0.2.84

- Finish unifying the **Obsidian Slate + Dacian Gold (`#d4a857`) + Electric Cyan (`#38bdf8`)** palette across all remaining Web UI elements (`internal/server/ui/style.css`), HTML email templates (`internal/server/email_templates.go`), and the PS4 HLS video player (`internal/server/server.go`).
- Update client download tracking Title ID to **`PLYR00001`** (`internal/server/client_release.go`) and update release links in `README.md` to `matrixn/PS4-Games-Server`.

## 0.2.83

- Updated official **`playarr-icon.png`** to the new **Sarmizegetusa Draco Hybrid** logo and harmonized the Web UI palette (`internal/server/ui/style.css`) with the unified **Obsidian Slate + Dacian Gold (`#d4a857`) + Electric Cyan (`#38bdf8`)** design system (replacing the rainbow icon ring with a gold + cyan electric pulse).

## 0.2.82

- Implement live **TorBox API v1** cloud storage support alongside **Feral Hosting / Remote HTTP** (`internal/server/torbox.go`, `cloud.go`, `cloud_enrich.go`, `cloud_test.go`, `ui/app.js`, `README.md`):
  - Lists cached/completed `.pkg` files and in-progress downloads via `GET /v1/api/torrents/mylist` (`Authorization: Bearer <api_key>`), honoring `scan.ignore_rus_only` and `has_rus_variant` tagging.
  - Resolves temporary direct CDN URLs via `GET /v1/api/torrents/requestdl` on `/cloud/pkg/<source_id>/tb-<tid>-<fid>/<file.pkg>` and issues **`HTTP 302`** redirects straight to TorBox CDN (0 MB NAS traffic, **TorBox API key never exposed to PS4 clients**).
  - Supports HTTP `Range` PKG header/icon inspection + IGDB enrichment for TorBox packages.
  - Removes `(coming soon)` badge in **Storage → Cloud Storage**: TorBox is now a full active provider with `Test Connection`, `Scan All Cloud Sources`, feed category, optional API base URL override, and proxy toggle.
  - Updated `README.md` to document **TorBox** and **Feral Hosting** cloud storage plus **Install Notes**.

## 0.2.81

- Add per-game **`Install Notes`** (`install_notes`) synced live to PS4 client catalogs:
  - Added `InstallNotes` (`json:"install_notes,omitempty"`) to `scanner.Record` (`internal/scanner/scanner.go`).
  - Added **`GET/PUT /api/v1/games/notes`** (admin-only, CSRF-protected) saving `install_notes` inside `metadata-overrides.json` (preserving any existing overrides, 16 KB limit) and added `"install_notes"` to `POST /api/v1/metadata/choice`.
  - Applied `install_notes` live in `effectiveCatalogs()` (`internal/server/cloud.go`) across **both internal and cloud games** so edits appear immediately in `/feeds/*` and `/api/v1/games` with zero rescan needed.
  - Added an inline **`Install Notes`** card/editor on the game detail page in the Web UI (`internal/server/ui/app.js`, `style.css`, `i18n.js`), visible as a dedicated **`INSTALL NOTES`** tab in the PS4 client app.

## 0.2.80

- Unify **Folders** and **Cloud Storage** into a single **`Storage`** page (`/admin?tab=storage`, with legacy `/admin?tab=folders` and `/admin?tab=cloud` redirected cleanly to the matching sub-tab):
  - Top-level **Storage Source Mode** visual selector (**`Both Storages`**, **`Internal Storage Only`**, **`Cloud Storage Only`**) that applies immediately across library listings, PS4 feeds, and **all background tasks**.
  - **`Internal Storage`** tab: existing folder mappings with **`+ Add Folder`** and **`Save Folders`** moved to the **top toolbar**.
  - **`Cloud Storage`** tab: unlimited **multi-source provider manager (`sources[]`)** with **`+ Add Cloud Source`** at the top, selectable **`Feral Hosting / Remote HTTP`** (working now, with per-source `Test Connection` reusing saved secrets by `source_id`) and **`TorBox API (coming soon)`** placeholder, automatic legacy single-source migration, per-source `/cloud/pkg/<source_id>/...` `HTTP 302` direct redirects, and source badges in the indexed files table.
- Make **all background tasks** respect `storage_mode`:
  - `Scan Library` / `Full Rescan` & scheduled startup/interval scans trigger internal and/or cloud scans according to `storage_mode` (new async `POST /api/v1/tasks/cloud-scan` endpoint for the Tasks UI).
  - `Cache Missing Artwork` / `Refresh All Artwork (Replace)` scan `effectiveCatalogs(c)` (internal + cloud according to `storage_mode`), check `igdb.cover_url` fallback when replacing local covers, and log a clear message instead of a silent `0 items` when games only use embedded/local covers.
  - `Verify & Build Missing HLS (1080p)` / `Force Rebuild All HLS (1080p)` collect video IDs via `effectiveCatalogs(c)` so cloud games are included.
  - Add active Storage Mode banner on **Tasks** and `nav.storage` + Storage UI translations across all 6 languages (`internal/server/ui/i18n.js`).

## 0.2.79

- Make `[RUS]`-only package filtering configurable via **`scan.ignore_rus_only`** (default `false` for clean open-source defaults) in **Settings → Scanning** (`internal/config/config.go`, `internal/scanner/scanner.go`, `internal/server/cloud.go`, `internal/server/ui/app.js`), with a clear explanation noting that `[Eng]`, `[MULTI]`, and `[MULTI+RUS]` releases remain indexed and receive an `RU variant` chip when a matching ignored `[RUS]` copy exists.

## 0.2.78

- Ignore Russian-only bracketed releases (`[RUS]` / `[Rus]`, case-insensitive) in both **internal NAS scanning** (`internal/scanner/scanner.go`) and **Cloud Storage scanning** (`internal/server/cloud.go`) via shared `ps4.ShouldIgnoreFilename()` (`internal/ps4/filename.go`), while keeping `[Eng]`, `[MULTI]`, and `[MULTI+RUS]` packages indexed normally and tagging matching non-Russian siblings with **`has_rus_variant`** / **`RU variant`** header chip when an ignored `[RUS]` copy exists on disk/cloud.

## 0.2.77

- Add **HTTP Range Remote PKG Inspection + IGDB Enrichment** for **Cloud Storage / Feral Hosting** (`internal/server/cloud_enrich.go`, zero SSH/SFTP required):
  - Uses `httpRangeReaderAt` (`HTTP 206 Partial Content`) with existing `ps4.Parse` to read official PS4 `TITLE`, `TITLE_ID`, `CONTENT_ID`, `APP_VER`, `min_fw`, languages, SDK version, changelog, and extract embedded **`icon0.png`** covers directly to `<DataDir>/covers/cloud-<hash>.png` without downloading full multi-GB PKGs.
  - Passes ready cloud packages through Playarr's existing **IGDB Enricher** so cloud games automatically receive HD covers, backdrops, screenshots, YouTube trailers, summaries, genres, ratings, and developers/publishers.
  - Caches inspected headers/covers/metadata in `cloud_catalog.json` so subsequent scans are instant.

## 0.2.76

- Detect in-progress cloud downloads (`.pkg.part` and `.pkg.!qb`) in **Settings → Cloud Storage** (`internal/server/cloud.go`, `internal/server/ui/app.js`):
  - Reports both `file_count` (ready `.pkg`) and `downloading_count` (in-progress) in `Test Connection`, `Scan Cloud Now`, and KPI cards.
  - Displays an **Indexed Cloud Files** table in admin with green **`Ready`** and amber **`Downloading`** badges.
  - Keeps incomplete `.pkg.part` / `.pkg.!qb` files excluded from PS4 `/feeds/` so consoles never attempt to install unfinished packages.

## 0.2.75

- Add **Cloud Storage / Feral Hosting Integration** (`internal/config/config.go`, `internal/server/cloud.go`, **Settings → Cloud Storage**, `/admin?tab=cloud`):
  - Simple setup using your Feral Hosting Nginx URL (supports recursive Nginx/Apache `autoindex` HTML and JSON index, optional Basic Auth, and optional `?token=` secret) with a copy-paste 2-command SSH setup guide.
  - **`/cloud/pkg/<path>`** serves packages via **`HTTP 302` direct redirect** straight to Feral Hosting (0 MB traffic through your Synology NAS), with optional proxy fallback (`Range` header pass-through).
  - Add **Storage Source Mode** selector (**`Both storages (Internal + Cloud)`**, **`Internal Storage only`**, **`Cloud Storage only`**) applied across `/feeds/` and `/api/v1/games`.
  - Add **`Test Connection`** and **`Scan Cloud Now`** endpoints (`POST /api/v1/cloud/test`, `POST /api/v1/cloud/scan`) with persistent `<DataDir>/cloud_catalog.json` cache and full integration test (`cloud_test.go`).

## 0.2.74

- Upgrade multilingual UX across public & admin pages (`internal/server/ui/i18n.js`, `guide.js`, `style.css`):
  - Use razor-sharp inline vector **SVG flags** (matching `/guide`) at full opacity with **2-letter codes (`EN`, `RO`, `ES`, `FR`, `DE`, `IT`)** on all public pages.
  - Remove the miniature flag row from the bottom of the Setup Guide CTA card on `/login`.
  - Switch the logged-in / admin top banner selector to a **compact dropdown** matching the banner color (`var(--ps-blue)`), showing only the active flag + 2-letter code.
  - Keep first-visit IP auto-detection and prioritize explicit visitor selections (`ps4_ui_lang_manual` in `localStorage`) across every page.
  - Add exact-phrase DOM translation (`PHRASES` + throttled `MutationObserver`) covering admin headings, tables, buttons, KPI labels, tabs, and filter options across all 6 languages.

## 0.2.73

- Add site-wide 6-language **i18n** (`en`, `ro`, `es`, `fr`, `de`, `it`, `internal/server/ui/i18n.js`, served at `/i18n.js`):
  - Unified persistence across ALL pages (`ps4_ui_lang` + `playarr_guide_lang` synced with `/guide`) with automatic first-visit IP detection via `/api/v1/guide/lang`.
  - Real PNG flag language switcher bar in the top-right corner of public pages (`/login`, `/contact`, `/recovery`, `/confirm-code`, `/verify`, `/setup`) and in the top header bar when signed in.
  - Translates Login/Register, Contact, navigation sidebar, search placeholder, and global footer across all 6 languages.

## 0.2.72

- Add public **Contact** page (`/contact`, `internal/server/contact.go`, `POST /api/v1/contact`) inviting users to contribute, suggest features, or report bugs via GitHub Issues or by sending a CAPTCHA-protected, rate-limited message straight to the administrator's email through the configured mail transport.
- Link **`Contact`** in the global footer on all pages (public and authenticated) and below the login card.

## 0.2.71

- Switch Leaflet map tiles in **System → Analytics** from CARTO (now requiring an API key) to keyless **Esri `World_Dark_Gray_Base`** dark-mode tiles — free, no API key, no watermark.

## 0.2.70

- Replace the simplified SVG world map in **System → Analytics** with a real interactive dark-mode world map powered by self-hosted **Leaflet 1.9.4** (`internal/server/ui/leaflet.js`, `leaflet.css`, `LEAFLET_LICENSE.txt`, served locally for strict CSP) and free **CartoDB Dark Matter** (`OpenStreetMap` + `CARTO`) tiles — featuring pan/zoom, glowing color-coded markers (online / PS4 / web), auto-fit bounds, and dark-themed popups with country flags, alias, city, ISP, downloads, and bandwidth.

## 0.2.69

- Serve `/analytics.js` in `internal/server/server.go` asset route whitelist so **System → Analytics** and **System → Downloads** load their dedicated views instead of falling through to **General** settings (regression test added in `features_test.go`).

## 0.2.68

- Fix `Cannot read properties of null (reading 'length')` error when opening **System → Users** with no invite codes yet (`internal/server/invites.go` now returns `[]` instead of `null`; defensive fallback added in `internal/server/ui/app.js`). Also ensure `analytics` returns `[]` instead of `null` for empty `pins` and `versions`.

## 0.2.67

- Add **Analytics & World Map** page (**System → Analytics**, `/admin?tab=analytics`, `internal/server/analytics.go`, `internal/server/ui/analytics.js`):
  - Self-contained interactive inline SVG **World Map** with glowing pins (online / PS4 / web), click-to-inspect details, and country breakdown table with real flag images.
  - **`24h` / `7d` / `30d` download traffic chart**, **Top 10 Downloaded Games** bar chart, and **PS4 Client Version Adoption** breakdown (latest vs outdated consoles).
- Add **Global Download History** page (**System → Downloads**, `/admin?tab=downloads`) backed by persistent `<DataDir>/download_history.json` (auto-backfilled from `clients.json`, capped at 5,000 entries) with search, country/type/range filters, and **RFC-4180 CSV export** (`/api/v1/downloads/export.csv`, formula-injection safe).
- Add **Persistent Multi-Provider Geo-IP Cache** (`internal/server/geoip.go`, `<DataDir>/geo_cache.json`):
  - Fallback chain (`ip-api.com` → `ipwho.is` → `ipapi.co`) resolving **country, city, ISP, and coordinates** (7-day hit TTL, 6h miss TTL).
  - Added **Retry Geo-IP** button (`POST /api/v1/clients/geo-refresh`) and `City · ISP` display in tooltips, tables, and the IP details modal.
- Add **Custom IP Aliases** (`PUT /api/v1/clients/alias`) displayed as badges in **System → Clients**, **Analytics**, and **Downloads**, with inline edit button.
- Add **Admin-Only Email Alerts** (`internal/server/email.go`): configurable toggles for **New country connected**, **Anonymous package download**, and **Daily traffic threshold (GB)**.
- Add **Invite Share Codes** (`internal/server/invites.go`, `<DataDir>/invites.json`): generate/revoke shareable `PLYR-XXXX-XXXX` codes with expiry and usage limits in **System → Users**, copyable link `/login?tab=register&invite=CODE`, and optional `invite_code` field on the Register tab.
- Show the footer (including server version and release date injected at build time, live online counter, **GitHub Server** and **GitHub PS4 Client** links, Setup Guide, and GPLv2 license) on all public pages (`/login`, `/setup`, `/guide`, `/recovery`, `/confirm-code`, `/verify`).

## 0.2.66

- Polish **System → Clients** UI:
  - Replace Unicode emoji country flags (which render as letters on Windows) with real PNG flag images from `flagcdn.com` with full country name tooltips and graceful text-code fallback.
  - Add client type icons (**PS4 Console App**, **Web Browser**, **CLI / Downloader**, **Other**) next to every IP address.
  - Make every IP clickable to open a details modal showing full stats, metadata, and the complete list of downloaded games/PKGs.
  - Deduplicate and refine user role/provider badges with inline SVG icons (removes duplicate `ADMIN` labels).
  - Clarify non-download bandwidth text (`— (N requests)` with tooltip) and `WAN` / `LAN` tooltips.
  - Replace the `Remove` button with a compact red `×` icon with tooltip and a custom Yes/No confirmation dialog.

## 0.2.65

- Upgrade **Connected Consoles & IPs** (`internal/server/clients.go`, **System → Clients**) with **country flags**, **live active downloads**, **transfer speed (MB/s)**, and **per-IP downloaded game history**:
  - Resolves country codes asynchronously via `CF-IPCountry` header or cached `lookupIPCountry()` (tracked by `sync.WaitGroup` and stopped cleanly on `Close()`).
  - Wraps `/pkg/` and `/downloads/playarr-client*.pkg` responses with an atomic `countingResponseWriter` to report live in-flight speed (`MB/s`), progress percentage, and completed download history (title, `TITLE_ID`, version, bytes, avg/peak speed, timestamp; last 20 transfers per IP).
  - Added **Active Downloads Live** panel (auto-refresh every 3s while downloading), country flag badges (`🇷🇴 RO`, `LAN`), **Bandwidth / Speed** column, expandable per-IP **Downloaded Games** list, and `online` / `active downloads` / `total bandwidth` KPI cards.
  - Added green/red **online status dots** next to every IP and user group in **System → Clients** (plus an **Online now** filter; 5-minute active window or in-flight download).
  - Added public aggregate **`GET /api/v1/presence`** endpoint and a live **online counter** next to the Playarr version in the page footer and sidebar footer (visible for all users, admin or not), counting both **logged-in web users** and **PS4 console app clients** (paired and anonymous).

## 0.2.64

- Release bump to verify automated Watchtower HTTPS webhook deployment after GitHub Actions publishes `ghcr.io/matrixn/ps4-games-server:0.2.64`.

## 0.2.63

- Fix time-dependent flake in `TestClientReleaseHelpersAndGuideEndpoints` (`internal/server/client_release_test.go`): use `time.Now().UTC().Format(time.RFC3339)` for `CheckedAt` instead of hardcoded `"2027-01-01T00:00:00Z"` so `GET /api/v1/client/release` does not trigger a background GitHub sync writing into `t.TempDir()` during test cleanup.

## 0.2.62

- Format `App` struct field alignment in `internal/server/server.go` with `gofmt` to pass `make check`.

## 0.2.61

- Upgrade **Connected Consoles & IPs** (`internal/server/clients.go`, **System → Clients**) with smart user grouping, console activation status, and anonymous public traffic tracking:
  - Automatically links logged-in web/OAuth sessions (`newUserSessionLocked`), cookie-authenticated downloads/requests, and paired console syncs/activations to the owning user account (`user_id`, `user_email`, `user_name`, `user_role`, `user_provider`, `last_login_at`).
  - Tracks per-IP activity tags (`client_pkg`, `self_update`, `update_check`, `feed`, `pkg`, `video`, `sync`, `pair_req`, `activate`, `login`, `guide`, `error`), so anonymous visitors downloading the public `.pkg` or viewing `/guide` are clearly visible even without an account.
  - Computes live `activation_status` (`activated` / `other_user` / `not_activated` / `anonymous`) and returns user-grouped data (`groups`, including a dedicated `_anonymous` group) alongside flat `clients`.
  - Upgraded **System → Clients** UI with **Grouped by User** (default) / **Flat IP List** toggle, 6 KPI cards (`unique IPs`, `known users`, `activated consoles`, `anonymous IPs`, `PKG downloaders`, `total requests`), filter (`All`, `PS4 App only`, `Activated consoles`, `Anonymous / No account`, `PKG downloaders`), per-user console strip, and color-coded status & activity chips.

## 0.2.60

- Add persistent **Connected Consoles & IPs** tracking (`internal/server/clients.go`, stored in `<DataDir>/clients.json`, bounded to 2,000 entries with throttled atomic flushes):
  - Extracts real client IPs from `X-Forwarded-For`, `X-Real-IP`, or `RemoteAddr` (labels `LAN` / `WAN`).
  - Automatically tracks PS4 app and catalog/download traffic (`/feeds/`, `/pkg/`, `/video/`, `/downloads/playarr-client*`, `/downloads/Playarr.self*`, `/api/v1/console/sync`, `/api/v1/client/*`, `/api/v1/device/*`, and `PS4-Games-Installer` User-Agent).
  - Enriches IP records with console name, `device_id`, firmware, app version, and linked account email whenever consoles sync, request a pairing code, or report errors.
- Add admin-only API endpoints `GET /api/v1/clients`, `DELETE /api/v1/clients?ip=<ip>`, and `DELETE /api/v1/clients?all=1`.
- Add admin-only **System → Clients** tab (`/admin?tab=clients`) with KPI summary cards, filter (`All` / `PS4 App only` / `Paired consoles only`), live search, one-click IP copy, relative timestamps, and entry removal.

## 0.2.59

- Mirror `Playarr.self` and `Playarr.self.sha256` from GitHub Releases for **Playarr-Loader** hot self-updates (Store-Loader-style 2-stage boot).
- Serve `/downloads/Playarr.self` and `/downloads/Playarr.self.sha256` on both main and HTTP download listeners, and expose `self_local_ready`, `self_sha256`, `self_download_url`, and `bgft_self_download_url` in `GET /api/v1/client/release`.

## 0.2.58

- Clarify the two PKG download button labels on `/guide` across all 6 languages: **Self-Hosted** for the clean PKG and **made specifically for this server** for the branded PKG.

## 0.2.57

- Mirror **both** clean (`PS4Game_installer-*.pkg`) and branded (`*_branded.pkg`) client packages from GitHub Releases (`internal/server/client_release.go`).
- Serve `/downloads/playarr-client.pkg` and `/downloads/playarr-client-branded.pkg` on the **HTTP download listener** (`PS4_DOWNLOAD_LISTEN` / `PS4_DOWNLOAD_URL`) too so PS4 `libSceBgft` auto-updates can always use plain HTTP even when the web UI runs behind HTTPS.
- Expose `bgft_download_url`, `branded_local_ready`, `branded_download_url`, and `bgft_branded_download_url` in `GET /api/v1/client/release`, and show the Branded PKG download option on `/guide` when available.

## 0.2.56

- Add **Library Audit & PKG Health** (`GET /api/v1/audit`, admin-only, `internal/server/audit.go`) and dedicated **System → Audit** tab:
  - Detects **duplicate packages**, **older superseded updates** (keeping the highest version per `TITLE_ID`), and **orphan updates/DLC** (missing base game) with total **reclaimable disk space**.
  - On-demand **Verify PKG Headers on Disk** (`?verify=1`) checking file existence, exact byte size, and `\x7fCNT` magic bytes.
  - Shows **Storage Breakdown** across PKG library, HLS video cache, cloud save backups, and mirrored client `.pkg`.
  - One-click **Copy Path** buttons on every flagged file.

## 0.2.55

- Add direct public URL links to **Sign In** (`/login`) and **Register** (`/login?tab=register`) on `/guide`: in the top bar, as a clickable Server URL inside the release card, and in a dedicated multilingual bottom CTA card (`Ready to play?`) after Step 5.

## 0.2.54

- Add public multilingual **PS4 + GoldHEN Setup Guide** at **`/guide`** (`internal/server/ui/guide.js`) in 6 languages (**English, Română, Español, Français, Deutsch, Italiano**) with crisp inline SVG country flags and automatic IP-based language detection (`GET /api/v1/guide/lang` supporting `CF-IPCountry`, `ip-api.com` with 1h cache, and `Accept-Language` fallback).
- Add **5 custom illustrated setup steps** (`internal/server/ui/guide/step1-server.jpg`–`step5-connect.jpg`) with click-to-zoom lightbox covering: Docker Compose server deploy (with copyable `compose.yaml`), admin account creation, copying `.pkg` to USB (`exFAT`/`FAT32`), GoldHEN Package Installer, and connecting the PS4 client via Server URL or **`Scan LAN`**.
- Add **GitHub Client PKG Mirror & Sync Tasks** (`internal/server/client_release.go`): checks `matrixn/PS4-Games-Installer` latest release every 6 hours (and ~2 min after startup), mirrors the `.pkg` under `<data_dir>/client-release/`, exposes live status at `GET /api/v1/client/release` and direct download at `GET /downloads/playarr-client.pkg`, and adds **`Sync Latest Playarr Client PKG (GitHub)`** / **`Force Re-download Client PKG (GitHub)`** under **System → Tasks**.
- Upgrade **`/login`** to a 2-column spotlight stage featuring an eye-catching **Setup Guide Companion Card** (live latest PKG version pill, tilted 3-step visual preview fan, 6 quick flag links, and glowing **`Open 5-Step Guide & Download PKG →`** button) visible before Login/Register.

## 0.2.53

- Split account recovery and activation code confirmation into two separate pages and remove one-click email auto-activation from activation emails:
  - **`/recovery`** is now strictly for requesting a new activation code email (email + math CAPTCHA → **Send New Code**), with no code input or activation button.
  - **Activation emails** display the `XXXX-XXXX` code and link directly to **`/confirm-code?email=...`** (**Confirm Code & Activate**), where the user enters the code to activate the account.
  - **`/confirm-code`** is a dedicated public page for entering email + `XXXX-XXXX` code (`POST /api/v1/auth/recovery/confirm`).
- Point the `#verify-banner` **Enter Code** button to `/confirm-code?email=...`.

## 0.2.52

- Add **`admin.email`** (`PS4_ADMIN_EMAIL`) to administrator config and expose an **Administrator email** field under **Settings → General → Security** (alongside username and password). Display it for the primary setup admin in **Users** (`GET /api/v1/users`).
- Route **all** administrator notifications (`new_user`, `console_paired` admin copy, `save_backup`, `daily_digest`, `weekly_digest`, `error_alert`, and default `email/test` target) strictly to `effectiveAdminRecipients` (`admin.email` combined with optional `email.admin_recipients`, deduplicated).
- Fix bug where newly registered users received the admin **New User Registered** HTML template (`TOTAL USERS`) with subject `"Welcome to Playarr — <name>"`; users now receive only the dedicated welcome + activation email (`"Welcome to Playarr — Activate your account"`) containing their `XXXX-XXXX` code, `/verify?token=...` link, and `/recovery` link.
- Split **Console Activated** notifications so admins receive server-wide counts while users receive a user-facing **Console Linked** email (`renderConsolePairedUserEmail`) without `Server Total`.
- Serialize Gmail OAuth2 token refresh/send calls (`gmailSendMu`) to prevent concurrent registration emails from racing, escape HTML fields in save-backup emails, and log `save_backup` email outcomes.
- Only auto-fill `email.admin_recipients` from the connected sender Gmail account when both `admin.email` and `admin_recipients` are empty.

## 0.2.51

- Log explicit `SENT`, `SKIPPED`, and `FAILED` outcomes for `new_user`, `welcome`, `activation`, and `console_paired` emails in **System → Logs** instead of silently discarding send errors.
- Log whether Google OAuth callback created a new user or signed into an existing user.

## 0.2.50

- Fix Google OAuth2 login/register bouncing back to `/login` after redirect: change `ps4_session` cookie from `SameSite=Strict` to `SameSite=Lax` (required so browsers send the session cookie on top-level GET redirects returning from Google) and base the `Secure` flag on the actual request (`r.TLS` / `X-Forwarded-Proto: https`) so LAN HTTP access works even when `PS4_PUBLIC_URL` uses HTTPS.
- Also allow `/saves` as a valid `next` return path after Google OAuth2 sign-in.

## 0.2.49

- Add **email activation with 7-day grace period** (`internal/server/verification.go`) for both Google OAuth and local registrations: sends HTML activation email with one-click `/verify?token=...` link and 8-character `XXXX-XXXX` code.
- Allow login during the 7-day grace period while displaying a persistent warning banner (`#verify-banner`) with days remaining, **Resend Email**, and **Enter Code** (`/recovery`).
- Deactivate accounts that remain unverified past 7 days (block manual and Google login with redirect/prompt to `/recovery`).
- Add public **`/recovery`** page (`POST /api/v1/auth/recovery/request` with PNG math CAPTCHA reporting clearly whether the email exists, plus `POST /api/v1/auth/recovery/confirm`) and subtle **`Forgot to activate your account?`** link on `/login`.
- Add **`Mark Verified`** button and verification badges in **Users** admin view (`/admin?tab=users`), plus `activation` template option in Email Preview/Test.

## 0.2.48

- Add Gmail-compatible HTML email suite (`internal/server/email_templates.go`) with inline CSS, PS4-blue Playarr header, KPI cards, horizontal library bars, and 7-day vertical download/error bar charts.
- Add configurable **`sender_name`** formatted as RFC 2047 UTF-8 display name (`Playarr Server <email@gmail.com>`).
- Send HTML + plain-text `multipart/alternative` emails for:
  - **New User Registered** (to admin + welcome email to user)
  - **Console Activated** (with linked console count summary for that account)
  - **Daily Digest** (configurable UTC hour)
  - **Weekly Digest — Every Saturday** (7-day trend chart, top downloads, new packages, saves, errors)
  - **System / Client Error Alerts** (deduplicated 5 min cooldown; triggers on HTTP `5xx` and new `POST /api/v1/client/error`)
- Add **`GET /api/v1/email/preview?template=...`** + interactive **`Preview Design`** modal (`<iframe sandbox="" srcdoc>`) and template selector for **`Send Test Email`** in **Settings → General → Email Notifications**.

## 0.2.47

- Add **Email Notifications** (`internal/server/email.go`) supporting both **Gmail OAuth2** (`Connect Gmail Account` button in Admin Settings allowing a separate sender Gmail account via Gmail REST API `gmail.send` over HTTPS, zero SMTP ports needed) and **SMTP / App Password** fallback.
- Add admin-only endpoints: `GET/PUT /api/v1/email`, `GET /api/v1/email/google/start`, `GET /api/v1/email/google/callback`, `POST /api/v1/email/google/disconnect`, and `POST /api/v1/email/test`.
- Trigger async email notifications (when enabled) on console pairing (`/activate`), save backup uploads, and new user registrations.
- Include `email.json` in server backups and redact `gmail_refresh_token` / `smtp_password` from API responses.
- Add unit tests covering secret redaction, disconnect, and UTF-8 MIME formatting (`internal/server/email_test.go`).

## 0.2.46

- Redesign `/login` as a centered glassmorphic card over an animated floating game-cover backdrop (`GET /api/v1/auth/wallpapers`, falling back to glowing orbs when empty) with the Playarr icon and wordmark.
- Split manual authentication into two crisp tabs (**Sign In** default, **Register** second tab) instead of a collapsed link below the form.
- Place **Login with Google** and **Register with Google** buttons clearly below the form (Google OAuth auto-creates new accounts on first sign-in).
- Add pure-Go server-side **PNG Math CAPTCHA** (`internal/server/captcha.go`: `GET /api/v1/auth/captcha`, `GET /api/v1/auth/captcha/<id>.png`) rendering wavy, noised `a+b=?` images — single-use, 5 min TTL, enforced on manual login and registration with auto-refresh on failure.
- Update server tests to solve generated CAPTCHAs and verify rejection of wrong/replayed answers (`TestCaptchaRejectedWhenWrongOrReplayed`).

## 0.2.45

- Fix env var parsing in `internal/config/config.go` for `PS4_USERS_ENABLED`, `PS4_USERS_ALLOW_REGISTRATION` (booleans), and `PS4_USERS_SESSION_TIMEOUT_MINUTES` (integer) so Docker containers no longer fail with `invalid PS4_USERS_ENABLED` / `invalid PS4_USERS_ALLOW_REGISTRATION`.
- Add unit test in `internal/config/config_test.go`.

## 0.2.44

- Hide the sidebar, global search, top action icons, and footer on `/login` and `/setup` (`body.auth-screen`) for a clean centered auth screen.
- Add configurable **`session_timeout_minutes`** (default `720` = 12h, range `5–43200`) in **Settings → General → Users, Google Sign-In & Console Pairing**, enforced in both server session expiry and cookie `MaxAge`.
- Auto-redirect to `/login?expired=1` on session expiry (both client-side `expires_at` timer + visibility check and any HTTP `401` API response).
- Restrict regular users (`role: "user"`) strictly to **Games** (`/library`), **Installed Games** (`/consoles`), **Save Backups** (`/saves`), and **Activate Console** (`/activate`); hide `Tags & Filters`, `Video Cache`, `Feeds`, `SETTINGS`, `SYSTEM`, `Users`, and top Settings gear icon.
- Add server-side redirect/guards so `/admin` redirects regular users to `/consoles`, and `/`, `/library` require login when `users.enabled=true`.
- Add dedicated **`/saves`** page (`Save Backups`) showing backed-up saves with date, size, hash, Download, and Delete.

## 0.2.43

- Add dedicated **Users** admin section in the sidebar (`/admin?tab=users`) with stats cards, account creation (`user` / `admin`), role switching, local password reset, console counts, and deletion.
- Always display the first account created during initial container setup as the protected **Primary Setup Admin** (`provider: "admin-setup"`, `primary: true`, cannot be deleted or downgraded from Users).
- Extend `/api/v1/users` with `POST` (create user) and `PUT` (edit name/role/password), and hide `SETTINGS`/`SYSTEM`/`Users` sidebar items from non-admin users.
- Add EN/RO translations (`nav.users`).

## 0.2.42

- Add opt-in multi-user system toggled by admin in **Settings → General → Users, Google Sign-In & Console Pairing** (`users.enabled`, `users.allow_registration`).
- Add **Google OAuth2 Sign-In** (`/api/v1/auth/providers`, `/api/v1/auth/google/start`, `/api/v1/auth/google/callback`) plus local email/password registration and login (`POST /api/v1/auth/register`).
- Add PS4 **device-code pairing flow** (`/activate`, `POST /api/v1/device/code`, `GET /api/v1/device/poll`, `POST /api/v1/device/activate`) issuing scoped `ps4_dev_...` Bearer tokens stored hashed in `users.json`.
- Upgrade `POST /api/v1/console/sync` to accept Bearer device tokens (and keep legacy single-user mode working when `users.enabled=false`).
- Add **`/consoles`** page showing linked consoles, live installed games, save backup sync status (`synced`, `needs_backup`, `remote_newer`, `no_backup`), last backup date, and upload/download/delete backup management (`GET/DELETE /api/v1/saves`, `POST /api/v1/saves/upload`, `GET /api/v1/saves/download`).
- Guard admin-only API routes and redact server config for non-admin sessions.
- Add end-to-end tests covering pairing, isolation, sync, and save backups (`internal/server/users_test.go`).

## 0.2.41

- Extend `ps4.Parse()` (`internal/ps4/pkg.go`) to read extended plaintext CNT/SFO metadata without decryption: `TITLE_00..TITLE_30` localized titles & languages, `PUBTOOLINFO` (`build_date`, `sdk_version`), `PARENTAL_LEVEL`, `APP_TYPE`, `ATTRIBUTE`, `entry_names` (`0x0200`), `pic0.png`/`pic1.png` flags, and `changeinfo/changeinfo*.xml` patch notes.
- Surface `pkg_meta` on catalog records (`internal/scanner/scanner.go`) when extended metadata is present.
- Add `POST /api/v1/pkg/inspect` (on-demand live inspection of a game's `.pkg` on disk) and `POST /api/v1/metadata/choice` (persist chosen field values + `field_sources` in `metadata-overrides.json`).
- Add **Inspect PKG** button next to **Refresh & Scan** on every Game Details page opening a side-by-side **PKG vs Metadata** compare modal with per-field radio selection and **Save Metadata**.
- Style all PKG-sourced fields, chips, titles, and changelog notes with subtle bold (`.src-pkg`).
- Add **Changelog** modal button on Update rows when `changeinfo*.xml` entries exist.
- Add EN/RO translations and unit tests (`internal/ps4/pkg_extra_test.go`).

## 0.2.40

- Add `ps4.ParseFilename()` (`internal/ps4/filename.go`) to extract structured metadata from real-world PKG paths and filenames: `file_name`, `relative_path`, `mapping`, `kind`, `label`, `parsed_version`, `app_version`, `base_version`, `firmware_target`, `backport`, `fix`, `fxd`, `repack`, `preorder`, `languages`, `content_scope` (`Text` / `Voice` / `Text + Voice`), `release_group`, and display `tags`.
- Include `file_info` on every catalog record in `/feeds/<category>` and `/api/v1/library` (additive, backward compatible).
- Display filename, full relative path, parsed label, version delta (`base → app`), colored metadata badges, and a `Copy Path` button in the Updates and DLC tables on the Game Details page.
- Add unit tests covering real filenames from the live feed (`internal/ps4/filename_test.go`).
- Add EN/RO translations for the new Updates/DLC table columns and `Copy Path`.

## 0.2.39

- Remove untracked local `.codex-attachments/` entries from `SOURCE_MAP.md` so CI `source-map.go -check` passes cleanly.

## 0.2.38

- Serve cached local `/covers/...` URLs in both `/api/v1/library` and `/feeds/<category>` when valid image files exist on disk (`withLocalCovers`).
- Add dedicated **Video Cache** view (`/library?view=videos`) with filter/search, Play, Rebuild, and Delete actions backed by `DELETE /api/v1/video-cache?id=<id>` and `POST /api/v1/video-cache/rebuild`.
- Add Prev / Next Trailer links and game title header inside `/watch/<id>` when sibling videos exist for the same game.
- Add periodic server-side log pruning (`pruneOldLogs(7*24*time.Hour)` every 6h) for API and video logs.
- Harden login rate-limiter IP extraction via `clientRemoteIP()` fallback when `net.SplitHostPort` fails.
- Regenerate `SOURCE_MAP.md`.

## 0.2.37

- Reorganize video cache on disk to `<video_id>/{mp4/<id>.mp4, hls/{index.m3u8, seg*.ts}}`.
- Add `Migrate MP4s & Build HLS (One-Time)` task (`POST /api/v1/tasks/migrate-videos`), `Verify & Build Missing HLS (1080p)`, and `Force Rebuild All HLS (1080p)`.
- Prioritize `/hls/<id>/index.m3u8` in `/watch/<id>`.

## 0.2.36

- Add internal video cache DB reconciliation (`reconcileVideoCacheDB`), `GET /api/v1/video-cache`, and clearer task labels (`Missing Only` vs `Overwrite All`).

## 0.2.35

- Add live 1080p HLS streaming (`GET /hls/<id>/index.m3u8` + `GET /hls/<id>/segNNN.ts`) using lossless `ffmpeg -c copy -bsf:v h264_mp4toannexb` (3s segments).

## 0.2.34

- Fix `yt-dlp` 1080p temp output path (`.tmp.mp4` instead of `.mp4.part`), pass `--ffmpeg-location filepath.Dir(ffmpegBin)`, and use `Merger+ffmpeg_o:-movflags +faststart`.

## 0.2.33

- Add live progress bars and mini-logs (`taskStatus` + 1.5s polling) under every scheduled task in `System → Tasks`.

## 0.2.32

- Add `PS4_VIDEO_CACHE_DIR` dedicated volume support (`/media-streams`) and persistent `index.json` DB.

## 0.2.31

- Bundle `ffmpeg` in Docker, add 1080p H.264+AAC faststart MP4 caching, and background `Pre-cache Missing Videos (1080p)` task (`PS4_VIDEO_CACHE_MAX_GB`).

## 0.2.30

- Pre-warm `yt-dlp` cache via XHR before attaching `<video>.src` on `/watch/<id>` to avoid cold-start timeouts.

## 0.2.29

- Add Playarr HTML5 `GET /watch/<id>` player page (`-10s`, `Play/Pause`, `+10s`, `Mute`, `Fullscreen`).

## 0.2.28

- Add configurable popup toast notifications (position dropdown, 1–20s slider, progress bar, hover pause, click-to-copy with LAN HTTP fallback, EN/RO translations).

## 0.2.27

- Add direct HTTP streaming proxy `GET /video/play/<id>.mp4` with `Range`/`206` support.

## 0.2.26

- Add dedicated Video Logs endpoint and UI tab with error stacktraces, and trigger CI push builds on `v*` tags only.

## 0.2.25

- Fix mutex deadlock in `recordHistory` (read `DataDir` before locking).

## 0.2.24

- Add `nodejs` runtime and `--js-runtimes node` for `yt-dlp` YouTube extraction.

## 0.2.17

- Fix Go formatting (`gofmt`) in `internal/server/server.go` so `make check` passes cleanly in CI.

## 0.2.16

- Bundle the standalone multi-arch `yt-dlp` binary (`amd64` / `arm64`) in the Docker image without emulation.
- Add public `GET /video/stream?id=<youtube_id>[&redirect=1]` endpoint with strict ID validation and 15s timeout to resolve direct H.264 MP4 streams for in-app PS4 playback via `libSceAvPlayer`.

## 0.2.15

- Update branding across title, sidebar footer and page footer to `Playarr v0.2.15`.

## 0.2.14

- Move settings save button into a sticky `*arr`-style top toolbar directly under the PS4-blue banner.
- Ensure browser `UI Settings` (language, theme, default view, density, date format) save reliably and apply translations immediately.

## 0.2.13

- Replace stacked inline YouTube iframes with a uniform 16:9 video card grid featuring thumbnails, centered Play button overlay, and automatic type badges (`Trailer`, `Launch Trailer`, `Gameplay`, `Walkthrough`, `Teaser`, `Review`, `Video`).
- Open videos in a modal player with Previous/Next (`← / →`) cycling, keyboard arrow support, and hover tooltips showing the next/previous video type and title.

## 0.2.12

- Add an `*arr`-style scheduled/manual artwork cache task (`GET /api/v1/tasks`, `POST /api/v1/tasks/cache-images`).
- Run automatically every hour in `Missing Only` mode (never overwriting already-valid images); manual `Replace All` mode refreshes every cover.

## 0.2.11

- Rebuild Game Details as a dedicated full-width Sonarr-style page with action toolbar (`Back`, `Refresh & Scan`, `Manage Updates`, `Manage DLC`, `Delete` with confirmation), full-width backdrop banner, cover poster, info chips (size, version, min FW, region, languages, HDD path), and quick links (`How to Play`, `Walkthrough`, `Cheats`, `IGDB`).
- Rename `Categories` to `Genres` (merging `genres` and `themes` into canonical slugs like `open-world`).
- Add clickable taxonomy filter tags for `Developers`, `Publishers`, `Genres`, and `Game Modes`.
- Add the `Tags & Filters` management page under `Games` to rename canonical slug labels globally or add manual custom tags.
- Add screenshot gallery with fullscreen lightbox and EN/RO multi-language support (`lang/en.json`, `lang/ro.json`) selectable from Settings.

## 0.2.10

- Update `SOURCE_MAP.md` to include `internal/server/ui/playarr-icon.png` so CI checks pass.

## 0.2.9

- Replace the sidebar brand symbol with the Playarr PNG icon and a rotating rainbow border.
- Serve the embedded Playarr icon as a web asset.

## 0.2.8

- Open game details directly inside the Games view, with a Back to Games action. Poster, table and overview entries use the same inline details view.
- Keep package links, screenshots, videos and related package details available in the game view.

## 0.2.7

- Simplify the Games page by removing its redundant scan-status panel.
- Show a green indicator beside Games in the sidebar while a library scan is running.

## 0.2.6

- Separate Games and client feed endpoints into dedicated views.
- Split administration into dedicated Settings and System pages for folders, scans, metadata, status, tasks and logs.
- Add security and browser UI preference controls, including theme, library view, density and date format.
- Add log-level filtering and task/status controls to the System views.

## 0.2.5

- Reorganize Settings and System navigation into grouped submenus for configuration, tasks and logs.

## 0.2.4

- Update the web interface to the Playarr PS4-blue presentation, including navigation submenus, game hero details, tags and log views.

## 0.2.3

- Remove the macOS runner from the CI matrix. This release does not introduce a separate server feature.

## 0.2.2

- Redesign the server web interface with a sidebar, library views and revised administration styling.
- Cache IGDB cover art and panoramic artwork alongside screenshots, with 384-pixel thumbnails for console library views. Existing libraries acquire missing images during a validating scan.

## 0.2.1

- Apply explicit network listeners and URLs when restarting with an existing config.json. Preserve other saved settings and validate the final port combination.
- Allow the stable-tag GHCR image build to run independently of native release runners.

## 0.2.0

- Add administrator-only exclusion toggles and persistent is_excluded booleans. Excluded packages remain in web browsing and feeds for clients to filter.
- Include shared favorites with star controls and persistent is_favorite booleans.
- Keep web library requests responsive while scan publication validates covers.
- Bump executable, footer, build/release defaults and Docker examples to 0.2.0.
- Build and smoke-test local Docker images and publish tagged GHCR images, including the latest alias for Synology deployments.

## 0.1.0

- Add persistent shared favorites with administrator-only star toggles on library cards, authenticated/CSRF-protected updates and immediate is_favorite booleans between size and min_fw in Game feeds.

- Show responsive embedded YouTube videos after game screenshots, with validated/deduplicated IDs, direct watch links, lazy loading and playback cleanup when details close.

- Add linked server/installer project credits, v0.1.0, copyright and GPLv2 terms to the shared footer.

- Update shared Game feeds guidance to name PS4 Games Installer.

- Rewrite the README for consumers around PS4 Games Installer, with library/details/admin screenshots, a password-free NAS Compose example and matching folder layout. Move advanced operations to EXPERT.md and development/release instructions to DEVELOPER.md.

- Reuse persisted screenshot validation when file fingerprints are unchanged, checkpoint completed IGDB lookups before downloading materials, exclude cache hits from update progress, and avoid repeating encrypted-section notices for unchanged packages.

- Consolidate administration messages into one visible Server log that follows the newest line as messages arrive.

- Rename the feed section to Game feeds and place it above library filters and games.

- Copy feed/package URLs directly on plain HTTP with a clipboard-command fallback. If browser policy blocks copying, select the URL in place instead of opening another dialog.

- Keep routine encrypted payload-section notices in scan logs instead of counting them as failures/warnings; unreadable metadata/icon warnings remain visible.

- Restore cached metadata with lightweight image existence checks at startup; defer full screenshot decoding and repair to visible scans so slow NAS storage does not block the HTTP listener.

- Show an indeterminate loading bar during page loads, directory browsing and interactive backend requests; keep routine polling quiet.
- Remove the full-configuration copy button; keep individual category feed URL copying.
- Replace oversized dark UI with a compact neutral theme, guided wizard, hidden advanced settings, clearer folder help and actionable errors.
- Show live package and IGDB progress bars on library/admin pages, with stage/count/current-title information and readable warning summaries.
- Publish local package catalogs before IGDB enrichment so initial feeds become usable while optional game details are still loading; retain published packages when enrichment is cancelled.

- Add an EXE-only Windows walkthrough and native Windows service install/start/stop/status/uninstall, limited Local Service account, graceful shutdown and service.log.
- Keep Windows double-click configuration/data beside the EXE and include WINDOWS.md in Windows archives; add real service lifecycle CI coverage.

- Close application instances in three server tests before temporary-directory cleanup, fixing Windows CI writer-lock removal failures.

- Start the server by running the binary directly; remove the serve subcommand and update native/container startup instructions.

- Native Go rewrite with embedded assets and JSON configuration; environment values seed missing fields.
- Added native PS4 parsing, incremental scans, deterministic catalogs, plaintext icon repair and cancellation.
- Added IGDB caches and rich metadata, local screenshots, offline operation and manual overrides.
- Added embedded library, token-gated setup, authenticated administration and range-capable downloads.
- Added copyable FPKGi client configuration, persistent settings, offline metadata restore and CLI lifecycle commands.
- Added six-platform archive creation, Docker/Compose delivery and native CI checks.
- Hardened Windows atomic replacement, repaired truncated images, restored cross-category cover sharing and rejected malformed IGDB responses without negative caching.
- Verified browser setup/admin/library, non-root Compose deployment, restart persistence, HTTP range/HEAD and six release cross-builds.
- Serve an embedded PNG fallback to PS4 clients, alongside the browser SVG fallback.

### Completion audit

- Preserve published downloads across pending mapping edits and hide disabled/repointed cached roots at restart; clean retired disk catalogs on the next scan.
- Retain entries for invalid directory roots, overlapping unavailable aliases and packages changing during failed reads; report scan write failures.
- Enforce cross-process configuration/data writer locks with automatic crash release and setup lock transfer.
- Correct setup listener restart notices, native Windows browsing, wizard Back state, canonical feed links and strict JSON/origin/duration validation.
- Cache immutable feed/library views, distinguish numbered IGDB sequels and repeated words, and report additional encrypted CNT entries without decryption.
- Build both Docker architectures without QEMU and export the OCI index in CI; keep checkout line endings portable.
