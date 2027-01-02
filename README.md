# Playarr (PS4 Games Server)

[![Native checks](https://github.com/matrixn/PS4-Games-Server/actions/workflows/ci.yml/badge.svg)](https://github.com/matrixn/PS4-Games-Server/actions/workflows/ci.yml)

Keep your PS4 `.pkg` files on a PC or NAS and browse them from your PS4. **Playarr** is a Sonarr/Radarr-inspired fork of PS4 Games Server designed especially for **Playarr (PS4 Games Installer)**: it creates the game catalog and serves the packages, covers, descriptions, screenshots, and video streams that the console client displays. FPKGi-compatible clients can use its feeds too.

## What's New in Playarr (Added Since Fork `v0.2.1`)

- **Sonarr/Radarr-style Playarr UI**: PS4-blue top banner, global search, rotating rainbow-bordered Playarr icon, dedicated left sidebar (`MEDIA`, `SETTINGS`, `SYSTEM`), and green live scan indicator dot beside `Games`.
- **Dedicated Library & View Modes**: clean `Games` page defaulting to base games, with `Posters` (status bar + size), dense `Table`, and `Overview` modes, plus live sorting and filtering (`Genres`, `Developers`, `Publishers`, `Game Modes`, `Type`, `Status`).
- **Full-Width Inline Game Details**: Sonarr-style hero banner with backdrop, overlapping cover poster, `Refresh & Scan`, `Manage Updates`, `Manage DLC`, `Delete` (with confirmation), quick links (`How to Play`, `Walkthrough`, `Cheats`, `IGDB`), info chips (size, version, min FW, region, languages, HDD path), and inline `Updates` / `DLC` tables.
- **Canonical Tags & Filters Manager**: unified `Genres` (`genres` + `themes`) with canonical slugs (e.g. `open-world`), clickable filter tags everywhere, and a dedicated `Tags & Filters` page to rename slugs globally or add custom tags.
- **Media Gallery & Video Player Modal**: screenshot gallery with fullscreen lightbox + 16:9 YouTube video cards with automatic type badges (`Trailer`, `Gameplay`, `Walkthrough`, etc.) and a cycling modal player with Previous/Next tooltips and keyboard navigation.
- **Organized `*arr`-Style Settings & System**: dedicated pages for `Folders`, `Scanning`, `Metadata`, `General` (with sticky top `Save Changes` toolbar, Security password confirmation & UI preferences), `Status`, `Tasks`, and `Logs` (with level filtering, download & weekly prune).
- **Multi-Language Support (EN / RO)**: built-in English and Romanian translations (`lang/en.json`, `lang/ro.json`), switchable live from `Settings → General → UI Language`.
- **Scheduled Artwork Cache Task**: hourly background task that caches missing artwork only (never overwriting valid files), plus manual `Missing Only` / `Replace All` execution from `System → Tasks`.
- **`yt-dlp` + `ffmpeg` 1080p HLS Video Cache & Player**: standalone multi-arch `yt-dlp` + `ffmpeg` bundled in Docker, live 1080p HLS streaming (`/hls/<id>/index.m3u8` + `/watch/<id>` HTML5 player with Prev/Next trailers), persistent `<id>/{mp4,hls}` layout (`PS4_VIDEO_CACHE_DIR`), DB reconciliation, one-time migration task, and dedicated **`Video Cache`** page (`/library?view=videos`).
- **DLC / Update Filename Parser (`file_info`)**: extracts versions, `A→V` delta, backport/firmware targets (`5.05`, `7.00-12.50`), `Fix Game Info`, `FXD`, `Repack`, `Pre-Order`, languages (`RUS`, `FR`, `ENG`), scope (`Text`/`Voice`), and release groups; shown with file path, colored badges, and `Copy Path` in Updates/DLC tables.
- **Deep Plaintext PKG Metadata & `Inspect PKG`**: parses `TITLE_00..TITLE_30` languages, `PUBTOOLINFO` (`build_date`, `sdk_version`), `PARENTAL_LEVEL`, `entry_names` (`0x0200`), `pic0`/`pic1`, and `changeinfo*.xml` patch notes (`Changelog` modal). Adds **`Inspect PKG`** next to `Refresh & Scan` to compare PKG vs Metadata and highlight PKG-sourced values in subtle bold (`.src-pkg`).
- **Opt-In Multi-User System, Google Sign-In, `/activate` Pairing & Cloud Saves**: admin toggle in `Settings → General`, Google OAuth2 + local registration, PS4 device-code pairing at `/activate`, **`/consoles`** live installed games dashboard with save backup status (`Synced`, `Needs Backup`, `Cloud Newer`, `No Backup`), and isolated save backup upload/download/delete (`/api/v1/saves/*`).
- **Observability, Toasts & Reliability**: configurable popup toast notifications (position, 1–20s slider, progress bar, hover pause, click-to-copy), live progress bars + mini-logs under every scheduled task, dedicated API Access & Video Logs (with stacktraces), automatic 6h/7d log pruning, and local `/covers/...` URL rewriting on `/feeds/` and `/api/v1/library`.
- **Cloud Storage (TorBox & Feral Hosting / Remote HTTP)**: unified **`Storage`** page (`/admin?tab=storage`) with **`Internal Storage`** and **`Cloud Storage`** tabs, top-level **Storage Source Mode** (`Both`, `Internal Only`, `Cloud Only`), unlimited cloud providers (`TorBox API` via `mylist`/`requestdl` and `Feral Hosting` / Nginx `autoindex` or JSON index), `HTTP 302` direct CDN redirects (0 MB NAS traffic, zero TorBox API key exposure to PS4), HTTP `Range` remote PKG inspection + IGDB enrichment, and storage-mode-aware scan/artwork/HLS tasks.
- **Per-Game Install Notes**: inline editor on game detail pages (`GET/PUT /api/v1/games/notes`) synced live to the PS4 client's dedicated **`INSTALL NOTES`** tab.
- **Leaner CI**: runs push builds on `v*` tags only (skipping `main`/`master`); publishes multi-arch `amd64`/`arm64` Docker images to `ghcr.io/matrixn/ps4-games-server:latest`.

You can also browse the whole library in a web browser. The server runs as one executable on Windows, Linux or macOS, or in Docker on a NAS. No database or additional runtime is needed for the executable.

## A look inside

**Games Library:** Sonarr/Radarr-inspired PS4-blue interface with live search, sorting, canonical filters (`Genres`, `Developers`, `Publishers`, `Game Modes`), view modes (`Posters`, `Table`, `Overview`), and a green scan indicator in the sidebar.

[![Playarr Games Library](docs/screenshots/library.png)](docs/screenshots/library.png)

### Gallery (click any screenshot to view full size)

| Game Details (Hero Banner) | Overview, Tags, Updates & DLC | Media Gallery & Videos |
| :---: | :---: | :---: |
| [![Game details hero banner](docs/screenshots/game-details.png)](docs/screenshots/game-details.png) | [![Overview, taxonomy tags, updates and DLC](docs/screenshots/game-taxonomy.png)](docs/screenshots/game-taxonomy.png) | [![Screenshots gallery and video cards](docs/screenshots/game-gallery.png)](docs/screenshots/game-gallery.png) |

**Administration:** manage folders, scans, metadata, status, scheduled tasks and logs with level filtering.

[![Administration with scan status, server log and folder settings](docs/screenshots/admin.png)](docs/screenshots/admin.png)

## What it does

- **Organizes your packages.** Scans folders and subfolders, reads PS4 titles, versions and minimum firmware, and distinguishes games, updates and DLC.
- **Adds artwork and details.** Extracts available package covers. Optional IGDB adds descriptions, screenshots, genres, ratings and other game information; downloaded screenshots stay on your server. Available YouTube videos play in game details.
- **Client exclusions.** Administrators can mark titles for clients to hide. The web library still shows every title.
- **Shared favorites.** Signed-in administrators can star packages in the library. Favorites persist across scans and restarts and are included in Game feeds.
- **Keeps the library current.** Scan manually or on a schedule. Unchanged packages and cached materials are reused; missing or damaged images can be repaired. Games appear before optional online details finish.
- **Shows what is happening.** The web page shows loading and scan progress. Administration has scan controls, settings and a live log.
- **Feeds your PS4.** Copy a category's Game feed URL into PS4 Games Installer. Downloads support resuming; browser administration uses a separate login.

You supply the package files and a PS4 capable of running PS4 Games Installer. Keep the server running while browsing or downloading from it.

## Start on a PC

1. [Download a release](https://github.com/matrixn/PS4-Games-Server/releases) for your computer and unpack it. Most Intel/AMD PCs use **amd64**; Apple Silicon and ARM machines use **arm64**.
2. **Windows:** double-click `ps4-server.exe`. **Linux/macOS:** open a terminal in the unpacked folder and run `./ps4-server`.
3. Open the complete **Setup** link printed in the window, including `#token=...`. Follow the short setup steps below.

Leave the server window open. See the [Windows guide](WINDOWS.md) for a full example, firewall help and optional automatic Windows service.

## Start on a NAS with Docker

This example uses the same folder layout as the running NAS. Your packages stay in `/volume1/Games/_PS4/games`; configuration and generated artwork are stored separately.

1. Install Docker / Container Manager. Create the `config` and `data` folders shown below, and give the account running the container write access to both. It needs read access to the packages folder. See the [folder permission example](EXPERT.md#docker-ownership-updates-and-health) if needed.
2. Save [this Compose file](examples/compose.nas.yml) as `/volume1/docker/ps4-games-server.yml`. Change `192.168.1.20` to your NAS's LAN address. `1026:100` is an example user/group ID pair; use your account's IDs (the `id` command shows them).

```yaml
services:
  ps4-server:
    image: ghcr.io/matrixn/ps4-games-server:latest
    container_name: ps4-games-server
    user: "1026:100"
    ports:
      - "3000:8080"
    environment:
      PS4_LISTEN: ":8080"
      PS4_DATA_DIR: /data
      PS4_PUBLIC_URL: "http://192.168.1.20:3000"
      PS4_SCAN_STARTUP: "true"
      PS4_SCAN_INTERVAL_MINUTES: "5"
      PS4_MAPPINGS: '[{"id":"games","path":"/packages","category":"games","enabled":true}]'
      # Persistent 1080p MP4/HLS video cache
      PS4_VIDEO_CACHE_DIR: /media-streams
      PS4_VIDEO_CACHE_MAX_GB: "10"
      # Optional: Multi-user system, Google OAuth2 Sign-In & PS4 /activate pairing
      # PS4_USERS_ENABLED: "true"
      # PS4_USERS_ALLOW_REGISTRATION: "true"
      # PS4_GOOGLE_CLIENT_ID: "xxxx.apps.googleusercontent.com"
      # PS4_GOOGLE_CLIENT_SECRET: "GOCSPX-xxxx"
      # PS4_GOOGLE_REDIRECT_URL: "http://192.168.1.20:3000/api/v1/auth/google/callback"
    volumes:
      - /volume1/Games/_PS4/games:/packages:ro
      - /volume1/docker/dockers/ps4gamesserver/config:/config
      - /volume1/docker/dockers/ps4gamesserver/data:/data
      - /volume1/docker/dockers/ps4gamesserver/media-streams:/media-streams
    restart: unless-stopped
```

### Optional: Multi-User, Google Sign-In & Console Pairing (`/activate`)

1. Enable **Users, Google Sign-In & Console Pairing** in **Settings → General** (or set `PS4_USERS_ENABLED: "true"` in Compose).
2. For **Google Sign-In**, open [Google Cloud Console → Credentials](https://console.cloud.google.com/apis/credentials), create an **OAuth client ID** (`Web application`), and add `<PS4_PUBLIC_URL>/api/v1/auth/google/callback` under **Authorized redirect URIs**. *(Note: Google requires HTTPS for public domains outside `localhost`.)*
3. Paste the Client ID and Client Secret in **Settings → General** (or pass `PS4_GOOGLE_CLIENT_ID` / `PS4_GOOGLE_CLIENT_SECRET` via Compose) and save.
4. On the PS4 (**Playarr r50.47+**), open **Settings → Accounts → Link Console / Account (`/activate`)** to get a unique `XXXX-XXXX` code.
5. Sign in to Playarr in your browser, open **`/activate`**, enter the code, and press **X** again on the PS4 to link the console and sync live installed games + save metadata.
6. View your linked consoles, live installed games, save sync badges (`Synced`, `Needs Backup`, `Cloud Newer`, `No Backup`), and upload/download save backups at **`/consoles`**.

### Persistent Environment Variables

| Variable | Default | Description |
| --- | --- | --- |
| `PS4_LISTEN` | `:8080` | HTTP listen address inside the container |
| `PS4_DATA_DIR` | `data` | Persistent data dir (`catalogs`, `covers`, `users.json`, `saves/`) |
| `PS4_PUBLIC_URL` | — | LAN/HTTPS origin reachable by PS4 clients |
| `PS4_SCAN_STARTUP` | `true` | Run a package scan automatically on startup |
| `PS4_SCAN_INTERVAL_MINUTES` | `0` | Periodic scan interval (`0` = manual only) |
| `PS4_MAPPINGS` | `[]` | JSON array of `{id, path, category, enabled}` folder mappings |
| `PS4_VIDEO_CACHE_DIR` | `<data>/video-cache` | Persistent directory for `<video_id>/{mp4,hls}` and `index.json` |
| `PS4_VIDEO_CACHE_MAX_GB` | `4` | Video cache size cap in GB |
| `PS4_USERS_ENABLED` | `false` | Enable multi-user accounts, `/activate` pairing, `/consoles` & cloud saves |
| `PS4_USERS_ALLOW_REGISTRATION` | `false` | Allow local email/password sign-up on `/login` |
| `PS4_GOOGLE_CLIENT_ID` | — | Google OAuth2 Client ID |
| `PS4_GOOGLE_CLIENT_SECRET` | — | Google OAuth2 Client Secret |
| `PS4_GOOGLE_REDIRECT_URL` | `<public>/api/v1/auth/google/callback` | Google OAuth2 Authorized Redirect URI |

3. From `/volume1/docker`, start it and read the setup link:

```sh
docker compose -f ps4-games-server.yml up -d
docker compose -f ps4-games-server.yml logs -f
```

On Synology with the older Compose command, use `sudo docker-compose` in place of `docker compose`. You can also import the file as a Container Manager project and open its logs. Pressing Ctrl+C exits the log viewer; the container keeps running.

4. Open the printed Setup link. When opening it from your PC, replace `localhost:8080` with `192.168.1.20:3000`, keeping the `/setup#token=...` part. Use your actual NAS address.

Your files will look like this:

```text
/volume1/
├── Games/_PS4/games/                   # Your existing packages; read-only in Docker
│   ├── Example Game/game.pkg
│   ├── Example Game/update.pkg
│   └── Other Game/game.pkg
└── docker/
    ├── ps4-games-server.yml            # The Compose file above
    └── dockers/ps4gamesserver/
        ├── config/
        │   └── config.json            # Saved settings; created by setup
        └── data/                      # Created and maintained by the server
            ├── catalogs/games.json    # Game feed
            ├── covers/games/          # Package covers
            ├── covers/igdb/screenshots/ # Downloaded screenshots, grouped by Title ID
            ├── scan-cache.json        # Saved package details
            ├── metadata-cache.json    # IGDB details and image validation cache
            ├── favorites.json         # Shared favorite choices (after first save)
            ├── exclusions.json        # Client exclusion choices (after first save)
            └── metadata-overrides.json # Optional manual game information
```

In the wizard, Docker's package folder is **`/packages`** and its data folder is **`/data`**. These refer to the NAS folders mounted above. All packages in this example share the `games` feed; the package type still identifies updates and DLC. Back up both `config` and `data` to keep your settings and downloaded materials.

## Finish setup and connect your PS4

1. **Account:** choose your admin username and a password of at least 12 characters.
2. **Folders:** select your package folder. For the NAS example, keep `/packages` and category `games`.
3. **Connection:** enter the address your PS4 can reach: `http://192.168.1.20:8080` for a PC, or `http://192.168.1.20:3000` for the NAS example. In Docker, keep data storage at `/data`.
4. **Scanning:** enable startup scans and choose an automatic interval, or use `0` for manual scans.
5. **Game details:** optionally enter IGDB credentials for descriptions and screenshots. You can skip this and enable it later; see [IGDB setup](EXPERT.md#optional-igdb-details).
6. **Save and start:** sign in, open Administration and choose **Scan now** if a scan has not already started. Browse **Library** while it fills up.

In the library, click **Copy** beside the `games` URL under **Game feeds**. On your PS4, open **PS4 Games Installer → Options → Settings**, paste it into **Games JSON URL**, then choose **Test connection** and **Save settings**. For the NAS example the URL is:

```text
http://192.168.1.20:3000/feeds/games
```

Use your own server address. Your PC/NAS and PS4 need to reach each other on the network; allow the server port through the computer's firewall. Only administration needs your login—feeds and downloads are accessible to devices that can reach the server.

## More help

- [Windows walkthrough and automatic service](WINDOWS.md)
- [Expert guide](EXPERT.md): IGDB, extra folders, configuration, backups and troubleshooting.
- [Developer guide](DEVELOPER.md): source builds, tests, releases and publishing.
- [Changelog](CHANGELOG.md) · [GPLv2 license](LICENSE) · [Third-party notices](THIRD_PARTY_NOTICES.md)
