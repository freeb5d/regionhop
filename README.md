<div align="center">

**English · [Русский](README.ru.md) · [فارسی](README.fa.md) · [中文](README.zh.md)**

# regionhop

**Multi-region tunnel manager for a single Linux server or a Windows PC: Psiphon, WARP, Opera and Hola exits.**
Web panel, Telegram bot and SSH CLI. Every exit is a SOCKS5 proxy that stays local to the box — always.

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Go](https://img.shields.io/badge/panel-Go-00ADD8)](panel)
[![Platform](https://img.shields.io/badge/platform-Debian%2FUbuntu%2FFedora%2FArch%20%7C%20Windows-informational)](install.sh)
[![Release](https://img.shields.io/github/v/release/freeb5d/regionhop)](https://github.com/freeb5d/regionhop/releases/latest)

<p align="center">
  <a href="docs/screenshots/dashboard.png"><img src="docs/screenshots/dashboard.png" width="340" alt="Dashboard, night"></a>
  <a href="docs/screenshots/dashboard-light.png"><img src="docs/screenshots/dashboard-light.png" width="340" alt="Dashboard, day"></a>
  <a href="docs/screenshots/dashboard-mobile.png"><img src="docs/screenshots/dashboard-mobile.png" width="133" alt="Dashboard on a phone"></a>
</p>

</div>

---

## Contents

- [What it does](#what-it-does)
- [Requirements](#requirements)
- [Install](#install)
- [Windows](#windows)
- [Before you add a location](#before-you-add-a-location)
- [Using it](#using-it)
- [Available regions](#available-regions)
- [Exit region](#exit-region)
- [Exit engines: Psiphon, WARP, Opera, Hola](#exit-engines-psiphon-warp-opera-hola)
- [Upstream](#upstream)
- [Connect it to 3x-ui](#connect-it-to-3x-ui)
- [HTTPS for the panel](#https-for-the-panel)
- [Telegram bot](#telegram-bot)
- [Managing it over SSH](#managing-it-over-ssh)
- [Updating](#updating)
- [How it's laid out](#how-its-laid-out)
- [Security model](#security-model)
- [Uninstall](#uninstall)
- [License](#license)

## What it does

regionhop runs several tunnels — *locations* — on one server, each leaving the
internet through a different exit. The main engine is
[`psiphon-tunnel-core`](https://github.com/psiphon-labs/psiphon-tunnel-core),
where you pick the exit country; WARP, Opera and Hola are free extra engines
that need no account (see [Exit engines](#exit-engines-psiphon-warp-opera-hola)).
Whatever the engine, each location exposes its own SOCKS5 proxy — bound to
`127.0.0.1` only, so it is **never reachable from outside the box**. A small Go
web panel lets you add, remove, start/stop, and watch logs for each location
and see which one is actually connected; the same actions are available over
SSH via a `psictl` command, and from Telegram.

- ⚡ **No Go install, one download** — the installer fetches one prebuilt file with everything already compiled (on `amd64`/`arm64`/`armv7`); nothing is built on your server, which matters a lot on slow or restricted networks where downloading a whole toolchain and compiling from source is the step most likely to fail
- 🌍 **Multiple regions, one server** — spin up as many location tunnels as you want, each isolated in its own systemd unit
- 🔒 **Local-only by design** — every engine binds its SOCKS port to loopback *and* the port is blocked at the firewall as a second layer; nothing in the panel can expose them externally
- 🖥 **Web panel** — bcrypt-hashed password, signed session cookies, login-attempt lockout, random listen port chosen at install time
- 📡 **Real connection status** — the dashboard shows *connecting* vs. *active* (for Psiphon from the tunnel's own notices, for the other engines from a test connection through the proxy), plus the exit region and flag once it lands
- 🕒 **Auto restart** — restart all your locations, or just the ones you pick, on a schedule you choose (every N hours, days or weeks) from the panel's Settings page, so connections don't go stale over days of uptime
- 🌐 **Exit IP check** — the latency test also shows the address websites see for traffic through each location
- 🔀 **Upstream proxy** — on servers whose network blocks Psiphon, send every tunnel through a SOCKS/HTTP proxy or a V2Ray link (VLESS/VMess/Trojan/Shadowsocks, run by a bundled Xray) first — see [Upstream](#upstream)
- 🤖 **Telegram bot** — manage the panel from Telegram with buttons: add a location, restart, test, remove, get the backup
- 🔗 **3x-ui integration** — every location is added to your 3x-ui panel as a SOCKS outbound, automatically
- 🔐 **HTTPS for the panel** — use a certificate you already have (typed in, or read from 3x-ui)
- 🧩 **More exits than Psiphon** — WARP, Opera and Hola run as extra "engines", chosen per location, all as the same local SOCKS5 proxy
- ⌨️ **SSH-side control** — `psictl list|start|stop|restart|logs` for anyone who prefers the terminal
- ⚙️ **systemd-native** — every tunnel and the panel itself are ordinary systemd services: `systemctl status`, `journalctl`, auto-restart on failure, all work as expected
- 🔄 **Self-updating** — one command pulls the latest release and restarts the panel; the dashboard tells you when one's available
- 🌐 **Multi-language panel** — English, فارسی (Vazirmatn font, RTL), العربية (RTL), Русский, 中文; a switcher on every page, remembered per browser

## Requirements

- A systemd Linux server with `apt-get`, `dnf`, or `pacman`, reachable over SSH as root (or a user who can `sudo`). Expected to work on:
  - Debian 11 (Bullseye), 12 (Bookworm), and newer
  - Ubuntu 20.04 LTS, 22.04 LTS, 24.04 LTS, and newer
  - Fedora (current releases)
  - Arch Linux (and Arch-based derivatives like Manjaro)
  - Any derivative of the above with its package manager and systemd intact — e.g. Raspberry Pi OS (64-bit) on a Pi acting as the server
  - **Not supported:** distros without systemd (e.g. Alpine, which uses OpenRC) — the tunnel units, journal-based status/log reading, and sudoers-scoped `systemctl` control this project is built on all assume systemd is present
- `amd64`, `arm64`, or `armv7` for the fast path (one prebuilt bundle, no Go needed at all); any other architecture falls back to installing Go and building both the panel and the core from source automatically — everything else in the install works the same either way
- Your own Psiphon deployment config, only if you want Psiphon locations (see [Before you add a location](#before-you-add-a-location)); WARP, Opera and Hola need nothing

## Install

```bash
bash <(curl -Ls https://raw.githubusercontent.com/freeb5d/regionhop/master/install.sh)
```

This opens an interactive menu. For a first run, pick **1) Full setup** — it
detects your server's architecture and downloads a single bundle containing
both the panel and `psiphon-tunnel-core`'s `ConsoleClient` from the
[latest release](https://github.com/freeb5d/regionhop/releases/latest) (no Go
install needed on `amd64`/`arm64`/`armv7`; anything else falls back to
installing Go and building both from source), installs the systemd units,
adds firewall rules blocking external access to each location's SOCKS port, and
walks you through setting the panel's admin password. It prints the panel's
URL at the end — including a random path prefix (e.g.
`http://1.2.3.4:34521/a1b2c3d4e5f6/`), not just a random port. Save that
whole URL; the bare port with no path won't work, and (deliberately) won't
even tell a scanner anything is listening there — bare requests to the root
path get a generic 404, same as any other unknown path.

**Lost the address?** Run `sudo psictl panel-url` on the server, or open the
installer menu and choose **Show panel address** (option 11). It's built from
`PANEL_LISTEN` and `PANEL_PATH_PREFIX` in `/opt/psi-panel/panel/panel.env`.
(`psictl panel-url` is a shell command, not something to type into the menu —
the menu only takes numbers.)

You can re-run the same command any time to reopen the menu (reinstall the
core + panel, rotate the password, check status, uninstall, etc.) — it's
idempotent.

> Both the panel and `ConsoleClient` (Psiphon's own tunnel core) ship
> together in one `regionhop-linux-<arch>.tar.gz` bundle per release, for
> `amd64`, `arm64`, and `armv7` — installing either is just one download on
> those architectures. Neither is rebuilt against a newer upstream source
> automatically — each regionhop release pins the `ConsoleClient` version it
> ships, and `psictl update` always installs that same pinned bundle rather
> than fetching
> Psiphon's latest source at install time.

## Windows

Download `regionhop-windows-amd64.zip` from the
[latest release](https://github.com/freeb5d/regionhop/releases/latest)
(64-bit Windows 10 or 11), extract it to a folder of your own (not *Program
Files*) and run `psi-panel.exe`. Its window shows the panel's address
(`http://127.0.0.1:8443`) and, the first time only, a random password.

- Locations run as long as that window is open; closing it stops them all. The
  next start brings back every location you had not stopped.
- The panel and the proxies are reachable from this computer only. Point your
  browser or v2rayN at `127.0.0.1` and the location's port (SOCKS5).
- The files are not signed, so Windows SmartScreen may warn: *More info → Run anyway*.
- **Forgot the password?** Close it, delete `panel.env` and start it again; your
  locations stay.
- **Update:** close it and extract the new zip over the old folder. `data`,
  `configs` and `panel.env` are kept. There is no `psictl` on Windows.

## Before you add a location

**WARP, Opera and Hola locations need nothing from you** — add them straight
away (see [Exit engines](#exit-engines-psiphon-warp-opera-hola)). For **Psiphon**
locations:

Psiphon requires a config (`PropagationChannelId`, `SponsorId`, and usually
`RemoteServerListUrl`/signature public keys) issued to you by
[Psiphon Inc.](https://psiphon.ca) as a registered partner — regionhop has no
way to generate or fetch this, and doesn't ship any of it. Paste your own
config as a JSON object into the panel's **Psiphon config** page (or via the
installer's **Set Psiphon PropagationChannelId/SponsorId** menu option)
before adding your first location; every location added afterwards picks it
up automatically.

`EgressRegion`, `LocalSocksProxyPort`, `ListenInterface`, and
`DataRootDirectory` always come from regionhop itself and can't be
overridden by what you paste — that's what keeps every SOCKS proxy bound to
`127.0.0.1` no matter what your config contains.

## Using it

Open the panel URL printed at the end of setup, sign in, and:

1. **Psiphon config** (top-right) — paste your deployment config once (only needed for Psiphon locations)
2. **Add location** — pick a **Type** (Psiphon, WARP, Opera or Hola), a name and a region (WARP has none); a SOCKS port is assigned automatically
3. Watch the status badge go **connecting** → **active**, and, for Psiphon, the Exit
   column fill in with the region it actually landed on
4. **Restart** / **Stop** / **Remove** / **Logs** per location, as needed
5. Use the ⚡ button (or **Test all**) to measure latency. The result also
   shows the exit IP under it, looked up through that location's tunnel via
   `api.ipify.org` (with `checkip.amazonaws.com` as a fallback) — those
   services see only the exit address, never your own. The **Google** tab
   instead checks whether Google serves Gemini to that exit IP, and tells
   two kinds of "no" apart because they need different cures (hover the badge
   for the reason Google gave):
   - a green **OK**: the Gemini app was served;
   - a red **Blocked**: *this IP* was refused. Google answered with an error
     such as `403`, a CAPTCHA / `429`, a redirect to somewhere unexpected, or a
     page that is not the Gemini app, or could not be reached at all. A
     restart (new IP) can fix this;
   - a red **Region not supported**: Google says Gemini is not offered in this
     country ("isn't supported in your country" and similar). A new IP in the
     same region won't help, so use another region.
6. **Auto restart** (Settings page) restarts running locations on a
   schedule of 1 hour to 365 days — all of them, or only the ones you tick. It
   restarts one location at a time about 3 seconds apart, leaves stopped
   locations stopped, and shows the next restart time (UTC). Each restart
   briefly drops that location's connections. It can also **restart again
   until** a location comes back good: its real delay is under a limit you
   set, its exit IP differs from before the restart, and/or Gemini is not
   blocked on the new IP. After each restart the panel waits for the location
   to reconnect and runs the ticked checks; if one fails it restarts that
   location again, up to a "give up after N tries" limit (default 5, so a
   check that can never pass can't loop forever), then moves on to the next
   location. If Google says the whole region is not supported, it stops right
   away instead of using up the remaining tries, since another IP in that
   region can't help. Outcomes are logged (`psictl panel-logs`).

## Available regions

These are the regions you can pick when adding a location. The last column
says which engines offer that country (**Psiphon**, **Hola**; **Hola + WARP**
has the same countries as Hola); the **Type** list
in the *Add location* form shows only the regions of the engine you chose. The
other engines: **Opera** has three regions, `EU` (Europe), `AS` (Asia) and `AM`
(the Americas); **WARP** has no choice (Cloudflare serves the exit near your
server). Psiphon also has **Any (no preference)**, which lets Psiphon choose.

Psiphon: 29 countries · Hola: 49 countries · offered by both: 26.

**Europe 🌍**

| | Region | Code | Engines |
|---|---|---|---|
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e6-1f1f9.svg" width="20" alt="AT"> | Austria | `AT` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e7-1f1ea.svg" width="20" alt="BE"> | Belgium | `BE` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e7-1f1ec.svg" width="20" alt="BG"> | Bulgaria | `BG` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e8-1f1ed.svg" width="20" alt="CH"> | Switzerland | `CH` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e8-1f1ff.svg" width="20" alt="CZ"> | Czechia | `CZ` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e9-1f1ea.svg" width="20" alt="DE"> | Germany | `DE` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e9-1f1f0.svg" width="20" alt="DK"> | Denmark | `DK` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ea-1f1ea.svg" width="20" alt="EE"> | Estonia | `EE` | Psiphon |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ea-1f1f8.svg" width="20" alt="ES"> | Spain | `ES` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1eb-1f1ee.svg" width="20" alt="FI"> | Finland | `FI` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1eb-1f1f7.svg" width="20" alt="FR"> | France | `FR` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ec-1f1e7.svg" width="20" alt="GB"> | United Kingdom | `GB` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ec-1f1f7.svg" width="20" alt="GR"> | Greece | `GR` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ed-1f1f7.svg" width="20" alt="HR"> | Croatia | `HR` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ed-1f1fa.svg" width="20" alt="HU"> | Hungary | `HU` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ee-1f1ea.svg" width="20" alt="IE"> | Ireland | `IE` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ee-1f1f8.svg" width="20" alt="IS"> | Iceland | `IS` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ee-1f1f9.svg" width="20" alt="IT"> | Italy | `IT` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f1-1f1f9.svg" width="20" alt="LT"> | Lithuania | `LT` | Psiphon |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f3-1f1f1.svg" width="20" alt="NL"> | Netherlands | `NL` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f3-1f1f4.svg" width="20" alt="NO"> | Norway | `NO` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f5-1f1f1.svg" width="20" alt="PL"> | Poland | `PL` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f5-1f1f9.svg" width="20" alt="PT"> | Portugal | `PT` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f7-1f1f4.svg" width="20" alt="RO"> | Romania | `RO` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f7-1f1f8.svg" width="20" alt="RS"> | Serbia | `RS` | Psiphon |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f7-1f1fa.svg" width="20" alt="RU"> | Russia | `RU` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f8-1f1ea.svg" width="20" alt="SE"> | Sweden | `SE` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f8-1f1f0.svg" width="20" alt="SK"> | Slovakia | `SK` | Hola |

**Asia 🌏**

| | Region | Code | Engines |
|---|---|---|---|
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e6-1f1ea.svg" width="20" alt="AE"> | United Arab Emirates | `AE` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e7-1f1e9.svg" width="20" alt="BD"> | Bangladesh | `BD` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ed-1f1f0.svg" width="20" alt="HK"> | Hong Kong | `HK` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ee-1f1e9.svg" width="20" alt="ID"> | Indonesia | `ID` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ee-1f1f1.svg" width="20" alt="IL"> | Israel | `IL` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ee-1f1f3.svg" width="20" alt="IN"> | India | `IN` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ef-1f1f5.svg" width="20" alt="JP"> | Japan | `JP` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f0-1f1f7.svg" width="20" alt="KR"> | South Korea | `KR` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f5-1f1ed.svg" width="20" alt="PH"> | Philippines | `PH` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f8-1f1e6.svg" width="20" alt="SA"> | Saudi Arabia | `SA` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f8-1f1ec.svg" width="20" alt="SG"> | Singapore | `SG` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f9-1f1f7.svg" width="20" alt="TR"> | Turkey | `TR` | Hola |

**North America 🌎**

| | Region | Code | Engines |
|---|---|---|---|
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e8-1f1e6.svg" width="20" alt="CA"> | Canada | `CA` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f2-1f1fd.svg" width="20" alt="MX"> | Mexico | `MX` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1fa-1f1f8.svg" width="20" alt="US"> | United States | `US` | Psiphon, Hola |

**South America 🌎**

| | Region | Code | Engines |
|---|---|---|---|
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e6-1f1f7.svg" width="20" alt="AR"> | Argentina | `AR` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e7-1f1f7.svg" width="20" alt="BR"> | Brazil | `BR` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e8-1f1f1.svg" width="20" alt="CL"> | Chile | `CL` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e8-1f1f4.svg" width="20" alt="CO"> | Colombia | `CO` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f5-1f1ea.svg" width="20" alt="PE"> | Peru | `PE` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1fb-1f1ea.svg" width="20" alt="VE"> | Venezuela | `VE` | Hola |

**Oceania 🌏**

| | Region | Code | Engines |
|---|---|---|---|
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e6-1f1fa.svg" width="20" alt="AU"> | Australia | `AU` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f3-1f1ff.svg" width="20" alt="NZ"> | New Zealand | `NZ` | Hola |

**Africa 🌍**

| | Region | Code | Engines |
|---|---|---|---|
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ea-1f1ec.svg" width="20" alt="EG"> | Egypt | `EG` | Hola |

Psiphon and Hola pick the exit country only, not a specific city.

## Exit region

Once a location shows **active**, the dashboard's Exit column shows the
Psiphon server region it actually landed on, with a flag. This comes from
`psiphon-tunnel-core`'s own `ConnectedServerRegion` notice in the journal —
no outbound requests, no third-party service involved.

## Exit engines: Psiphon, WARP, Opera, Hola

Every location is run by an **engine**, chosen when you add it (in the panel's
*Type* list, or in the Telegram bot). All of them end up the same way, as a
SOCKS5 proxy on `127.0.0.1:<port>`, so testing, the firewall rules, auto restart,
the 3x-ui outbounds, backups and the bot work identically.

| Engine | Free, no sign-up | Choose the exit | Notes |
|---|---|---|---|
| **Psiphon** (default) | needs your own Psiphon config | any country from the list, or *Any* | the original engine |
| **WARP** | yes: a free anonymous Cloudflare account is created for you | **no**: Cloudflare serves the exit near your server | a restart creates a new account and tries another Cloudflare endpoint, which usually means a new IP |
| **Opera** | yes: Opera's free browser VPN | only **Europe, Asia or the Americas** (not countries) | HTTPS proxies of datacenter IPs, TCP only |
| **Hola** | yes: the Hola extension's free proxies | 40+ countries | datacenter IPs, unofficial; **only one direct Hola location per server** |
| **Hola + WARP** | yes | 40+ countries | Hola through a WARP account of its own, so you can add as many as you like; one extra hop |

Things to know before you rely on the last three:

- **They are unofficial.** WARP, Opera and Hola have no public API for this; the
  engines use the same calls their own apps make. They can stop working, or
  change, without notice. The panel then shows the location as *connecting* and
  `psictl logs <name>` shows why. Psiphon is the dependable one.
- **Exits that are datacenter IPs are blocked more often** by sites such as
  Google. Use the **Google** test tab on the location to see.
- **New IP:** *Restart*, the Telegram *New IP* button and auto restart give a new
  IP for WARP by registering a fresh account; for Opera and Hola the client
  picks a proxy again. The
  [Upstream](#upstream) setting applies to Psiphon, Opera and Hola, not to WARP.
- **One direct Hola location per server.** Hola refuses a second location from
  the same IP (`407 Auth Failed suspicious`), so the panel allows only one
  direct Hola location. For more, use **Hola + WARP**: each one registers a WARP
  account of its own and sends Hola through it, so Hola sees a Cloudflare
  address instead of your server's. You still pick the Hola country, and the
  countries are the same as for Hola.
- **Hola can refuse a session.** It sometimes marks the anonymous user it gave
  your server as suspicious (`407 Auth Failed suspicious` in `psictl logs`) and
  then refuses every connection. regionhop watches for that and asks Hola for a
  new session, waiting 5 minutes first and doubling the wait (up to 15
  minutes) each time it happens again. Restarting a Hola location over and over
  yourself makes it more likely.
- The Opera and Hola programs ([opera-proxy](https://github.com/Alexey71/opera-proxy)
  and [hola-proxy](https://github.com/snawoot-proxies-forks/hola-proxy), both MIT)
  are built in the release workflow from a **pinned** commit, not the latest, and
  installed by `psictl update`. Locations of the new kinds need a server that has
  been updated to this version; a backup that contains them is restored only on
  such a server.

## Upstream

If the server's own network blocks or throttles Psiphon, set an upstream on
the **Psiphon config** page. Psiphon, Opera and Hola locations then connect
through it, and running ones are restarted to pick up the change. WARP (and the
WARP part of Hola + WARP) is UDP and always connects directly:

- **SOCKS / HTTP proxy** — a URL like `socks5://127.0.0.1:1080` or
  `http://user:pass@host:3128` (passed to Psiphon's own `UpstreamProxyUrl`).
- **V2Ray** — paste a `vless://`, `vmess://`, `trojan://` or `ss://` link, or
  an Xray outbound JSON. regionhop runs it with a bundled Xray
  (`regionhop-upstream.service`) behind a SOCKS inbound on `127.0.0.1:18999`
  only, and checks the config with `xray run -test` before applying it.

**Test before you save.** The **Test** button next to *Save upstream* tries
the values currently in the form without saving them: it fetches your exit IP
through the proxy (or through a V2Ray link, run for a few seconds in a
temporary Xray on a spare local port) and shows ✓ with the exit IP and the
time, or ✕ with the reason. `socks4a://` can't be tested this way (Psiphon
itself supports it; Opera and Hola don't, and connect directly with it).

The upstream is included in [backups](#updating) too.

## Connect it to 3x-ui

If you use a 3x-ui panel on the same server, regionhop can add every location
to it as a SOCKS **outbound**, so you can route inbounds or users through a
location with 3x-ui's own routing rules.

1. In 3x-ui open **Settings → Security → API Token** and create a token.
2. In regionhop open **Settings → 3x-ui panel**, tick *Send my locations to
   3x-ui*, paste the panel address (with its web path, e.g.
   `http://127.0.0.1:2053/yourpath`) and the token, and press **Test**, then
   **Save**.

> **Use the local address, not the server's public IP.** Write the address as
> `127.0.0.1` (the server talking to itself), with 3x-ui's port and web path:
> `http://127.0.0.1:<port>/<path>`. Do **not** use the server's public IP or
> its domain name: connecting to the API that way usually fails (the request
> goes out through the network and the firewall, or the certificate does not
> match the address). To find the port and path, open 3x-ui's own settings
> (Settings → Panel), or look at the address you use in your browser. If your
> 3x-ui has SSL turned on, the `http://` address is switched to `https://`
> automatically, and its certificate is not checked on `127.0.0.1`.

Each location becomes an outbound named `regionhop-<name>` that points at its
local SOCKS port. Adding a location creates its outbound, removing one deletes
it, and the panel re-syncs when it starts. Only outbounds with the
`regionhop-` prefix are ever touched, and nothing is written unless something
changed (saving in 3x-ui restarts its Xray). The token is stored on the
server in `/opt/psi-panel/data/xui.json` (mode 0600) and never shown again.

If your 3x-ui uses HTTPS but you typed an `http://` address, regionhop follows
3x-ui's redirect and switches to the `https://` address by itself. If the
token is wrong or the web path is wrong, the error says which one it looks like.

## HTTPS for the panel

**Settings → SSL (HTTPS)** serves the panel over HTTPS with a certificate you
already have. Enter the full paths of the certificate file (full chain) and the
private key file on the server, for example `/root/cert/example.com/fullchain.pem`
and `/root/cert/example.com/privkey.pem`, tick *Enable SSL* and save. If you
also connected 3x-ui (see above), **Fill from 3x-ui** reads those two paths from
its settings for you.

The files are checked (a real certificate, an unencrypted key that matches it,
not expired), copied into the panel's data folder by a small root helper, and
copied again every 12 hours so a renewed certificate is picked up. HTTPS uses
the same port as before; while SSL is on, `http://` links redirect to
`https://`. Turn it off in the same place. The helper only accepts PEM
certificates and matching keys, so it can't be used to read other files.

## Telegram bot

Manage the panel from Telegram, with buttons.

1. In Telegram, talk to **@BotFather**, create a bot and copy its **token**.
2. Find your **numeric Telegram ID**: open your new bot and send `/start`. It
   replies with your number (a user name like `@name` does not work).
3. In regionhop open **Settings → Telegram bot**, tick *Turn on the Telegram
   bot*, paste the token and your ID (several admins: separate with commas), and
   save. The panel reads the bot's name from Telegram and shows it, and sends
   each admin a hello message. If an admin never opened the bot, press **Start**
   in it first.

What you can do in the bot:

- **Menu** (`/menu`): a main menu with 📋 Locations, ➕ Add location,
  🔄 Restart all, 💾 Backup and Help.
- **Locations**: every location with its status and exit country. Tap one for
  its card: 🔄 *New IP* (restart), 🧪 *Test* (delay and exit IP), 🔎 *Google*
  (is Google/Gemini open from that IP), ⏹ *Stop* / ▶ *Start*, 🗑 *Remove*. The
  card updates in place, so the chat stays tidy.
- **Add location**: pick a country from the buttons, confirm, done. The
  location is named after the country code (`gb`, `gb-2`, ...). You can also type
  `/add name REGION`, like `/add uk GB`.
- **Backup**: `/backup` sends the same JSON file as *Settings → Backup*.

Commands (most of them are also available as buttons):

| Command | What it does |
|---|---|
| `/menu` | main menu |
| `/list` | locations and their status |
| `/add` | pick a country from buttons and add a location |
| `/add <name> <REGION>` | add with your own name, e.g. `/add uk GB` |
| `/restart <name>` | restart a location (new IP) |
| `/on <name>  ·  /stop <name>` | start or stop a location |
| `/test <name>` | delay and exit IP |
| `/google <name>` | is Google/Gemini open from its IP |
| `/remove <name>` | remove a location (asks to confirm) |
| `/regions` | list of region codes |
| `/backup` | send the backup file |
| `/help` | help |

Only the admin IDs you list can use the bot, and only in a private chat with
it; anyone else is just told their own ID. Old messages are ignored after a
restart, and removing a location or restarting all asks for confirmation. The
panel only needs to reach `api.telegram.org` (it polls; there is no webhook and
no open port). The bot token is stored in `/opt/psi-panel/data/telegram.json`
(mode 0600) and is never shown again. Note that a backup sent through Telegram
contains your Psiphon config, so only add admins you trust.

## Managing it over SSH

```bash
psictl list                 # show all location units
psictl start de-1           # enable + start a location
psictl stop de-1
psictl restart de-1
psictl logs de-1            # last 200 journal lines
psictl panel-url             # print the panel's address again (run as root)
psictl panel-restart
psictl panel-logs
psictl check-update          # compare installed vs. latest GitHub release
psictl update                # update the panel to the latest release, restart it
```

## Updating

The dashboard shows a banner (checked hourly, or on demand via the **Check
for updates** button at the bottom of the page) when a newer release is
published, with an **Update now** button right there — clicking it runs the
update in the background and restarts the panel automatically.

That button is deliberately the *only* thing the panel can trigger as root:
it runs one fixed, root-owned script via a NOPASSWD `sudoers` rule scoped to
that exact path (see [Security model](#security-model)) — not an open shell.
It runs the same flow as:

```bash
psictl update
```

or, without `psictl` installed:

```bash
bash <(curl -Ls https://raw.githubusercontent.com/freeb5d/regionhop/master/install.sh) update
```

Any of the three fetches the latest release, reinstalls both the core and
the panel (from the prebuilt bundle when available), reinstalls the systemd
units, and restarts the panel. Tunnels that were already running keep using
the old core binary until you restart them — from the panel's **Restart**
button or `psictl restart <name>` — since replacing the file on disk
doesn't affect an already-running process.

## How it's laid out

| Path | Purpose |
|---|---|
| `install.sh` | Interactive installer / menu, safe to re-run |
| `panel/` | Go web panel (auth, dashboard, settings) |
| `systemd/psi-tunnel@.service` | One systemd template, instantiated per region as `psi-tunnel@<name>` |
| `systemd/psi-panel.service` | The panel's own systemd unit |

On the server, everything lives under `/opt/psi-panel/`:

```
/opt/psi-panel/
├── core/ConsoleClient       # built Psiphon tunnel-core binary
├── core/xray                # Xray: V2Ray upstream, and the WARP engine
├── core/opera-proxy         # Opera engine (pinned build)
├── core/hola-proxy          # Hola engine (pinned build)
├── configs/<name>.json      # one generated Psiphon config per Psiphon location
├── data/<name>/             # per-location data dir (Psiphon data, WARP account)
├── data/tunnels.json        # panel's registry of locations
├── panel/psi-panel          # panel binary (downloaded or built)
├── panel/extra-config.json  # your pasted Psiphon deployment config
└── VERSION                  # currently installed regionhop version
```

## Security model

- Each location's `LocalSocksProxyPort` and `ListenInterface: "lo"` are
  applied *after* merging your pasted Psiphon config, so nothing you paste
  in can move a SOCKS port off loopback — that guarantee doesn't depend on
  the content of your config at all.
- Firewall rules additionally drop external traffic to each location's own
  SOCKS port as defense-in-depth, independent of the config. They cover only
  the ports regionhop itself assigned (kept in a dedicated `REGIONHOP-SOCKS`
  iptables chain), so other software on the same server — a 3x-ui panel or
  inbound that happens to use a port in 19000–19999, say — is never blocked.
  New locations also skip any port something else is already listening on.
- **Ports.** The installer also asks for the web panel port (Enter = random). It asks which SOCKS port range to use for the local SOCKS proxies. Press Enter for the default (19000–19999) or type your own, e.g. `30000-30999`. It is saved as `SOCKS_PORT_RANGE` in `/opt/psi-panel/panel.env`.
- The panel itself: bcrypt password hash, HMAC-signed session cookies,
  `HttpOnly`/`SameSite=Strict` cookies, and a 5-attempt login lockout per
  IP. Every tunnel-manipulating route requires an authenticated session.
  Changing the admin password also rotates the session secret, signing out
  every existing login. The server sets read/write/idle timeouts and request
  size limits, and sends `no-referrer`, `nosniff`, `X-Frame-Options: DENY`
  and `no-store` headers.
- **The panel is served over plain HTTP.** Your password and session cookie
  cross the network unencrypted, so anyone on the path between you and the
  server can read them. Use it only from a network you trust, or put an
  HTTPS reverse proxy in front of it, or bind it to `127.0.0.1` in
  `/opt/psi-panel/panel/panel.env` (`PANEL_LISTEN`) and reach it through an
  SSH tunnel.
- A backup file contains your Psiphon config and any upstream credentials in
  plain text — treat it like a password.
- The panel process runs as an unprivileged `psipanel` system user. It has
  no standing root access. Everything it can do as root goes through one
  narrowly-scoped `sudoers` rule limited to exactly
  `systemctl {enable --now|disable --now|restart}` on each location's own
  unit by its exact name (enumerated explicitly, not a `psi-tunnel@*`
  wildcard — some `sudo` builds are compiled without wildcard support and
  reject one outright), `systemctl restart psi-panel`, and executing three
  fixed, root-owned scripts by exact path: `self-update.sh` for the
  **Update now** button, `refresh-sudoers.sh`, which regenerates that same
  per-location allowlist whenever a location is added or removed, and
  `install-cert.sh`, which takes a certificate and a key file for the HTTPS
  setting and accepts only a real certificate chain with a matching,
  unencrypted key (it re-encodes what it copies, so it can't be used to read
  other files). Nothing else on the box, and no open shell access, is
  reachable through it.
- Every location's unit runs `psi-panel run-location <name>`, which reads the
  location from the registry and builds the engine's command line itself from
  validated fields (name, port range, a region from that engine's fixed list);
  programs are only ever taken from the root-owned `core/` directory, never
  from a file the panel can write. The Opera and Hola programs are built in the
  release workflow from pinned commits.
- Each location's own systemd service additionally runs with
  `NoNewPrivileges`, `ProtectSystem=strict`, and a scoped `ReadWritePaths`.

## Uninstall

Re-run the installer and choose **Uninstall everything** — it stops and
removes every unit, deletes `/opt/psi-panel`, and removes the `psictl`
helper, the sudoers rule, and the `psipanel` system user.

## License

[MIT](LICENSE)
