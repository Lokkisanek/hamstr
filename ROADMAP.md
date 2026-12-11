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
- [x] Desktop agent (command line) for Windows, macOS, Linux: back up chosen folders on a schedule
- [x] Agent runs in the background: launchd, systemd, Windows service
- [ ] Tray icon and a small settings window for the agent
- [ ] Scheduled repository verification

## v0.3 — Files 📁
Everything Hamstr has backed up, browsable like a cloud drive.
- [x] Browse every device's folders in the web UI
- [x] Previews: images, PDF, text, audio and video
- [x] Download a file
- [x] Download a folder as a zip
- [ ] Restore to the original device
- [x] Search by name across all devices
- [x] Browse any earlier backup of a folder
- [ ] Version history of a single file

## v0.4 — Photos 📸
- [ ] Photo and video timeline from all devices, by date taken
- [ ] Fast thumbnails, full-screen viewer, map, albums
- [ ] Duplicates across devices shown once

## v0.5 — Android 🤖
- [ ] Flutter app: pairing by QR code, automatic photo & video backup
- [ ] Backup rules: Wi-Fi only, charging only, at home only
- [ ] Files and Photos in the app

## v0.6 — iPhone 🍏
- [ ] iOS build of the Flutter app with background photo backup
- [ ] TestFlight beta, then App Store

## v0.7 — Home Assistant 🏠
- [ ] Home Assistant add-on (with Ingress)
- [ ] HA integration via HACS: sensors, services, events
- [ ] Hamstr as a backup location for Home Assistant backups
- [ ] Notifications: backup failed / device overdue

## v0.8 — Plugins & AI 🧠
- [ ] Plugin host, manifest, permissions, catalog
- [ ] Plugin SDKs: Go, Python, TypeScript
- [ ] Official AI indexer plugin: natural-language photo search, faces, OCR, captions
- [ ] Official plugins: S3/B2 off-site copy, ntfy and Telegram notifiers

## v0.9 — Packaging 📦
- [ ] Synology, TrueNAS and Unraid packages
- [ ] Signed Windows installer, notarized macOS package

## Later
- [ ] Two-way sync and uploading files from the web (a "Drive" next to backups)
- [ ] Share links for files and albums
- [ ] Time Machine destination for Macs
- [ ] Full Windows system image backup and bare-metal restore
- [ ] Full iPhone backup over the local network (server-side, `libimobiledevice`)
- [ ] Off-site Hamstr-to-Hamstr replication with a friend
- [ ] Shared family albums

## v1.0 — Stable
Stable API and plugin API, documented upgrade path, independent security review.
