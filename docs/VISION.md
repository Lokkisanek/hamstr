# Vision

## One sentence

Hamstr automatically backs up every device in a household to a server the household owns,
makes that data searchable, and makes restoring it painless.

## Who it is for

- **Home-labbers and Home Assistant users** who already run a server at home and want one
  backup system instead of five.
- **Families** where one technical person sets it up and everyone else just installs an app
  and forgets about it.
- **Privacy-conscious people** who want Google Photos / iCloud convenience without the cloud.

## Principles

1. **Your data never leaves your control.** No telemetry, no required account, no cloud relay.
   Off-site copies go only where *you* point them.
2. **Don't reinvent the backup engine.** Deduplication, encryption and integrity checks are
   hard to get right. Hamstr builds on a proven engine and spends its effort on the experience
   around it.
3. **Restore is the product.** Every feature is judged by how it helps you get data *back*:
   browse, search, preview, restore a single file or a whole device. Hamstr regularly verifies
   that backups are restorable.
4. **Set up once, then invisible.** Pair a device with a QR code and never think about it again,
   until something needs attention.
5. **Runs on small hardware.** The core must run on a Raspberry Pi or Home Assistant Green.
   Heavy work (AI indexing) is optional and can run on another machine.
6. **Extensible by default.** Anything that is not core — new sources, destinations, AI models,
   notification channels — is a plugin, and official features use the same plugin API as the
   community.
7. **Beginner-friendly, expert-capable.** Sensible defaults in the UI; everything also available
   through a documented API and config files.

## Non-goals (for now)

- Being a cloud service or offering hosted storage.
- Real-time file sync between devices (use Syncthing or Nextcloud; Hamstr can back them up).
- Replacing a full photo editor. Hamstr browses, searches and organizes; it does not edit.
- Enterprise features (LDAP, multi-tenant, compliance retention).

## What makes Hamstr different

| | Immich | Kopia / restic | Hamstr |
|---|---|---|---|
| Phone photo backup | ✅ | ❌ | ✅ |
| Computer folders / system image | ❌ | ✅ (CLI/GUI per machine) | ✅ central management |
| Home Assistant integration | ❌ | ❌ | ✅ |
| AI photo search | ✅ | ❌ | ✅ + local vision-model captions |
| Community plugins | ❌ | ❌ | ✅ |
| One dashboard for every device | ❌ | ❌ | ✅ |
