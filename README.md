<div align="center">

# 🐹 Hamstr

**Your data, safely hoarded.**

Self-hosted backup for your whole home — phones, computers and Home Assistant —
with AI-powered photo search and a community plugin ecosystem.

*Status: early development (v0.1) — not usable for real backups yet. Star the repo to follow along.*

</div>

---

## Why Hamstr?

A hamster stuffs everything that matters into its cheeks and carries it back to a safe burrow.
Hamstr does the same for your digital life: every device in your household quietly sends its data
home to **your own server** — no cloud subscription, no third party looking at your photos.

Existing tools are great at one thing each: Immich for photos, Kopia/restic for files,
Time Machine for Macs, Home Assistant's built-in backups for your smart home.
Hamstr brings them together:

- **One server, every device** — iPhone, Android, Windows, macOS, Linux and Home Assistant in a single dashboard.
- **Runs anywhere** — Docker, Home Assistant add-on, Synology, TrueNAS, Unraid, Proxmox, Raspberry Pi.
- **AI photo indexing** — search your library in plain language ("dog on the beach last summer"), faces, OCR, auto-captions. Runs locally, never in someone else's cloud.
- **Plugins** — the community can add new sources, destinations, AI processors and notifiers without touching the core.
- **Smart-home native** — Home Assistant sensors, notifications and automations ("back up my phone when it is home, on Wi-Fi and charging"), and Hamstr as a backup location for Home Assistant itself.
- **Restore is a first-class feature** — a backup you can't restore is not a backup.

## What it will back up

| Device | What | How |
|---|---|---|
| iPhone / iPad | Photos, videos, selected files | Hamstr iOS app |
| Android | Photos, videos, folders | Hamstr Android app |
| Windows | Folders, full system image | Hamstr Agent (`.exe`) |
| macOS | Folders, Time Machine target | Hamstr Agent + built-in Time Machine share |
| Linux | Folders | Hamstr Agent |
| Home Assistant | Full HA backups | Hamstr HA integration (backup agent) |

See the [roadmap](ROADMAP.md) for what comes when.

## Try the development build

```bash
docker compose -f deploy/docker/compose.yaml up -d --build
docker logs hamstr        # shows the one-time setup code
```

Open http://localhost:4267 and follow the setup wizard. Right now you can create your account,
choose where backups are stored and save your recovery kit; backing up devices comes next —
see the [roadmap](ROADMAP.md).

## Repository layout

```
server/      Hamstr server (Go): API, scheduler, storage, plugin host
web/         Web UI (Svelte + Vite): setup, dashboard, browsing, restore
agent/       Desktop agent (Go): Windows, macOS, Linux
mobile/      Mobile app (Flutter): iOS + Android
plugins/     Plugin SDK and official plugins (incl. the AI indexer)
ha/          Home Assistant add-on and integration
deploy/      Docker Compose, Synology, TrueNAS and Unraid packaging
docs/        Vision, architecture and design documents
```

## Documentation

- [Vision](docs/VISION.md) — what Hamstr is and is not
- [Architecture](docs/ARCHITECTURE.md) — how the pieces fit together
- [Plugins](docs/PLUGINS.md) — the plugin system design
- [Roadmap](ROADMAP.md) — planned milestones
- [Contributing](CONTRIBUTING.md) — how to help

## License

Hamstr is licensed under the [GNU AGPL-3.0](LICENSE).
Plugins talk to Hamstr over its public API and may use any license their authors choose.
