# Hamstr Agent

Backs up folders on a Windows, macOS or Linux computer to your Hamstr server.

Files are deduplicated, compressed and **encrypted on the computer** before they are sent. The
server stores them in this device's own repository (see
[ADR 3](../docs/adr/0003-one-repository-per-device-over-webdav.md)). Only changed parts of
changed files are uploaded after the first backup.

> **Status:** command-line agent. Running it as a background service and a tray icon are the
> next steps (see the [roadmap](../ROADMAP.md)).

## Get it

Until there are releases, download a build from the latest successful
[CI run](https://github.com/Lokkisanek/hamstr/actions/workflows/ci.yml) (artifact
`hamstr-agent`), or build it yourself with Go 1.26+:

```bash
cd agent
go build -o hamstr-agent ./cmd/hamstr-agent
```

## Use it

1. In Hamstr, open **Devices → Pair a computer**. You get a one-time code, valid 10 minutes.
2. On the computer:

   ```bash
   hamstr-agent pair --server http://192.168.1.10:4267 --code ABCD-2345
   hamstr-agent add ~/Documents ~/Pictures
   hamstr-agent backup
   ```

3. Keep it backing up every hour (or `--every 6h`, minimum 5 minutes):

   ```bash
   hamstr-agent run
   ```

| Command | What it does |
|---|---|
| `pair --server URL --code CODE [--name NAME]` | Pairs this computer. The name defaults to its hostname. |
| `add PATH...` / `remove PATH...` | Chooses what to back up. Removing a folder keeps its backups. |
| `folders` | Lists the folders that are backed up. |
| `backup` | Backs up all folders now. |
| `run [--every 1h]` | Keeps running and backs up on a schedule. Picks up `add`/`remove` without a restart. |
| `status` | Last backup, its result per folder, and the schedule. Works offline. |
| `snapshots` | Lists the backups stored on the server. |
| `unpair` | Forgets the server on this computer. Remove the device in Hamstr to revoke its access. |

If a backup fails (for example, the server is off), `run` tries again after 15 minutes.

## Where it keeps things

| What | Where |
|---|---|
| Settings and device credentials (`config.json`, readable only by you) | `~/Library/Application Support/hamstr-agent` (macOS), `%AppData%\hamstr-agent` (Windows), `~/.config/hamstr-agent` (Linux) |
| Cache (safe to delete) | `~/Library/Caches/hamstr-agent`, `%LocalAppData%\hamstr-agent`, `~/.cache/hamstr-agent` |

Set `HAMSTR_AGENT_DIR` to keep everything in one folder instead (useful for testing or running
several agents).

## What it sets up in the repository

On first connection the agent:

- turns on `zstd-fastest` compression;
- skips `.DS_Store`, `Thumbs.db` and trash folders;
- keeps Kopia's default history: 10 latest, 48 hourly, 7 daily, 4 weekly, 24 monthly and
  3 yearly backups per folder;
- becomes the repository's maintenance owner, so space from expired backups is freed.

## Security notes

- The device token and repository password are stored in `config.json`. Anyone who can read
  your user files can read them, just as they could read the files being backed up.
- Over plain `http://` the device token can be seen on your network. The data itself is
  already encrypted. Outside your home network, put Hamstr behind HTTPS.
- A device can only reach its own repository. Removing it in Hamstr revokes access at once.

## Development

```bash
go test ./...
```

The tests run real Kopia backups against a small fake Hamstr server.
