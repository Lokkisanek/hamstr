# Plugin system

> Status: design proposal.

Hamstr keeps its core small. Everything else — and that includes official features like AI
indexing — is built as a plugin on the same public API the community uses.

## Plugin types

| Type | Does | Examples |
|---|---|---|
| **Source** | Brings data *into* Hamstr from somewhere new | Google Photos import, IMAP mailbox, WhatsApp export, router configs |
| **Destination** | Copies the repository *out* for off-site safety | S3, Backblaze B2, a friend's Hamstr server, USB drive rotation |
| **Processor** | Analyzes or enriches stored assets | AI indexer (CLIP search, faces, OCR, captions), duplicate finder, video transcoder |
| **Notifier** | Tells people about things | Home Assistant, Telegram, ntfy, e-mail, Discord |
| **UI extension** | Adds a page or panel to the web UI | Map view, statistics, a processor's settings screen |

A single plugin may implement several types.

## How plugins run

- **Out of process.** Each plugin runs as its own container (or process on bare-metal
  installs). A crash in a plugin never takes down backups.
- **Any language.** Plugins talk to the server over HTTP: they receive events via webhooks and
  call the Hamstr API with a scoped token. Official SDKs for Go, Python and TypeScript make
  this a few lines of code.
- **Declared permissions.** A manifest lists exactly what the plugin may do; the admin
  approves it on install, like phone app permissions.

## Manifest: `hamstr-plugin.yaml`

```yaml
id: com.example.ai-indexer
name: AI Indexer
version: 0.1.0
description: Natural-language photo search, faces and OCR.
author: Hamstr Team
license: AGPL-3.0
image: ghcr.io/example/hamstr-ai-indexer:0.1.0
types: [processor, ui-extension]
permissions:
  - assets:read          # download original files
  - assets.metadata:write
  - events:subscribe
subscribes:
  - asset.created
  - asset.deleted
resources:
  gpu: optional          # runs on CPU, faster with a GPU
  memory: 2Gi
config:
  - key: model
    type: select
    options: [small, large]
    default: small
```

## Lifecycle

1. **Install** from the plugin catalog (a Git-hosted index, similar to HACS) or by URL.
2. **Approve** the requested permissions.
3. Hamstr starts the container and gives it a scoped API token.
4. The plugin registers its capabilities and receives events.
5. **Update / disable / remove** from the web UI.

## Core events (initial set)

`asset.created`, `asset.updated`, `asset.deleted`, `snapshot.completed`,
`snapshot.failed`, `device.paired`, `device.offline`, `verify.failed`.

## Open questions

- Should simple, trusted plugins be able to run in-process as WebAssembly (e.g. via
  Extism) to avoid a container per plugin on small hardware?
- How do plugins on Home Assistant OS run, where Hamstr cannot start arbitrary containers?
  (Likely: plugins are bundled into the add-on or shipped as separate add-ons.)
- Signing and verifying plugins in the catalog.
