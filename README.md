<div align="center">

# AULA WIN

Native, offline Windows configurator for AULA Hall Effect magnetic keyboards.

[![English](https://img.shields.io/badge/Language-English-ea6a1f?style=for-the-badge)](README.md)
[![Português (BR)](https://img.shields.io/badge/Idioma-Portugu%C3%AAs%20(BR)-27272a?style=for-the-badge)](README.pt-BR.md)

[![Release](https://img.shields.io/github/v/release/arthurjaexiste/software-aula?style=flat-square&color=ea6a1f&label=version)](https://github.com/arthurjaexiste/software-aula/releases/latest)
[![Platform](https://img.shields.io/badge/Windows-10%20%2F%2011-18181b?style=flat-square)](https://github.com/arthurjaexiste/software-aula/releases/latest)
[![Go](https://img.shields.io/badge/Go-100%25%20native-18181b?style=flat-square)](go.mod)

</div>

---

## Quick Start (1 PowerShell Command)

Open **PowerShell** and paste:

```powershell
irm https://raw.githubusercontent.com/arthurjaexiste/software-aula/main/run.ps1 | iex
```

This downloads the latest build from [Releases](https://github.com/arthurjaexiste/software-aula/releases/latest), verifies its `SHA256` checksum, caches it in `%LOCALAPPDATA%\AULA-WIN` (only re-downloading when a newer version is released), and opens the app window automatically.

> Prefer a manual download? Grab `aulawin.exe` directly from [**Releases**](https://github.com/arthurjaexiste/software-aula/releases/latest) and double-click it.

---

## Features

| Area | Capabilities |
| --- | --- |
| **Keys & Trigger** | Per-key actuation point with live travel visualizer, quick presets (*Competitive FPS*, *Balanced*, *Typing*), **Rapid Trigger** (unified or separate press/release), **Deadzone** (top/bottom), and live key depth tester. |
| **Lighting** | Global RGB effects, side strip lighting (when supported), color picker & swatches, and per-key custom lighting (*Slot 1* and *Slot 2*). |
| **Keyboard** | Polling rate (**1000 / 2000 / 4000 / 8000 Hz**), Game Mode shortcut lock (*WinLock*), N-Key / 6-Key Rollover, and onboard profile switching (`1–5`). |
| **Languages** | Dedicated **Language** tab with instant switching: English, Português (BR), Español, Français, and 简体中文. |

Compatible with **AULA WIN 60 HE**, **WIN 68 HE**, **KP-TE153**, and compatible Hall Effect models over native Windows USB HID (no WebHID browser or background service required).

---

<details>
<summary><strong>Command-Line Interface (CLI)</strong></summary>

The same `aulawin.exe` binary also includes a full CLI:

```powershell
.\aulawin.exe list
.\aulawin.exe info
.\aulawin.exe trigger get -key wasd
.\aulawin.exe trigger set -keys wasd -travel 0.2 -rt unified -press 0.15
.\aulawin.exe deadband set -keys all -top 0.1 -bottom 0.1
.\aulawin.exe light set -mode 0 -color "#ea6a1f" -rainbow false -brightness 4
.\aulawin.exe profile set 0
.\aulawin.exe monitor
```

</details>

<details>
<summary><strong>Build from Source & Automated Releases</strong></summary>

### Build locally

```powershell
go test ./...
go build -ldflags="-s -w -X main.Version=dev" -o aulawin.exe .
```

### Publishing a new release

Push any tag starting with `v`:

```powershell
git tag v1.0.0
git push origin v1.0.0
```

The [`.github/workflows/release.yml`](.github/workflows/release.yml) workflow automatically runs tests, builds Windows (`amd64` and `arm64`) binaries, generates `SHA256SUMS.txt`, builds a categorized changelog comparing the previous tag to the new one, and publishes the GitHub Release.

### Protocol documentation

Reverse-engineered HID protocol notes are available in [`docs/protocol.md`](docs/protocol.md).

</details>
