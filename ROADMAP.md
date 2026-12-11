# Roadmap

Milestones are ordered; each one should be usable on its own. Dates are intentionally absent —
this is a community project built in spare time.

## v0.1 — Foundation 🏗️
- [x] Architecture decision records: backup engine, database
- [ ] Architecture decision record: API style
- [x] Go server skeleton: config, logging, health endpoint, SQLite
- [x] Multi-arch Docker image built by GitHub Actions
- [x] Docker Compose quick start
- [x] First-run setup wizard: admin account, storage location, encryption recovery kit
- [x] Sign-in with sessions and a first dashboard

## v0.2 — Computers 💻
- [x] Device pairing with a one-time code (QR code comes with the mobile apps)
- [ ] Desktop agent for Windows, macOS, Linux: back up chosen folders on a schedule
- [ ] Web UI: device dashboard, snapshot browser, restore a file or folder
- [ ] Scheduled repository verification

## v0.3 — Home Assistant 🏠
- [ ] Home Assistant add-on (with Ingress)
- [ ] HA integration via HACS: sensors, services, events
- [ ] Hamstr as a backup location for Home Assistant backups
- [ ] Notifications: backup failed / device overdue

## v0.4 — Android 🤖
- [ ] Flutter app: pairing, automatic photo & video backup
- [ ] Backup rules: Wi-Fi only, charging only, at home only
- [ ] Photo timeline in web UI and app

## v0.5 — iPhone 🍏
- [ ] iOS build of the Flutter app with background photo backup
- [ ] TestFlight beta, then App Store

## v0.6 — Plugins & AI 🧠
- [ ] Plugin host, manifest, permissions, catalog
- [ ] Plugin SDKs: Go, Python, TypeScript
- [ ] Official AI indexer plugin: natural-language search, faces, OCR, captions
- [ ] Official plugins: S3/B2 off-site copy, ntfy and Telegram notifiers

## v0.7 — Packaging 📦
- [ ] Synology, TrueNAS and Unraid packages
- [ ] Signed Windows installer, notarized macOS package

## Later
- [ ] Time Machine destination for Macs
- [ ] Full Windows system image backup and bare-metal restore
- [ ] Full iPhone backup over the local network (server-side, `libimobiledevice`)
- [ ] Off-site Hamstr-to-Hamstr replication with a friend
- [ ] Shared family albums

## v1.0 — Stable
Stable API and plugin API, documented upgrade path, independent security review.
