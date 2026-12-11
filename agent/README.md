# Hamstr Agent

Backs up folders on a Windows, macOS or Linux computer to your Hamstr server.

Files are deduplicated, compressed and **encrypted on the computer** before they are sent. The
server stores them in this device's own repository (see
[ADR 3](../docs/adr/0003-one-repository-per-device-over-webdav.md)). Only changed parts of
changed files are uploaded after the first backup.

> **Status:** command-line agent that runs as a background service. A tray icon comes later
> (see the [roadmap](../ROADMAP.md)).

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

3. Let it back up every hour in the background, also after a restart:

   ```bash
   hamstr-agent install
   ```

   On Windows, run this in PowerShell opened with **Run as administrator**. To change how often
   it backs up, run `hamstr-agent run --every 6h` once (minimum 5 minutes; press Ctrl+C), then
   `hamstr-agent install` again.

| Command | What it does |
|---|---|
| `pair --server URL --code CODE [--name NAME]` | Pairs this computer. The name defaults to its hostname. |
| `add PATH...` / `remove PATH...` | Chooses what to back up. Removing a folder keeps its backups. |
| `folders` | Lists the folders that are backed up. |
| `backup` | Backs up all folders now. |
| `run [--every 1h]` | Keeps running in the terminal and backs up on a schedule. Picks up `add`/`remove` without a restart. |
| `install` | Runs the agent in the background and starts it automatically (see below). Run it again after updating the agent. |
| `uninstall` | Stops running in the background. Settings and backups are kept. |
| `status` | Whether it runs in the background, the last backup and its result per folder. Works offline. |
| `snapshots` | Lists the backups stored on the server. |
| `unpair` | Forgets the server on this computer. Remove the device in Hamstr to revoke its access. |

If a backup fails (for example, the server is off), it tries again after 15 minutes.

Every command accepts `--dir PATH` to use another settings folder (same as `HAMSTR_AGENT_DIR`).

## Running in the background

`hamstr-agent install` copies the agent to a fixed place (so you can delete the downloaded file)
and registers it with the system:

| System | How it runs | Starts | Agent copied to |
|---|---|---|---|
| macOS | launchd agent `io.github.lokkisanek.hamstr-agent` | when you log in | `~/Library/Application Support/hamstr-agent/bin` |
| Linux (your user) | systemd user unit `hamstr-agent.service` | when you log in; `sudo loginctl enable-linger $USER` keeps it running when logged out | `~/.config/hamstr-agent/bin` |
| Linux (as root) | systemd unit `hamstr-agent.service` | at boot | `/usr/local/bin` |
| Windows | service "Hamstr Agent" (Local System), restarts after failures | at boot, before anyone signs in | `C:\Program Files\Hamstr Agent` |

It runs with low CPU and disk priority. Its output goes to `agent.log` in the settings folder
(rotated at 5 MB); `hamstr-agent status` shows where.

**macOS privacy:** macOS asks before background programs read Documents, Desktop, Downloads or
iCloud Drive. If a backup reports unreadable files, open System Settings → Privacy & Security →
Full Disk Access, click **+**, press **Cmd+Shift+G** and paste the agent path that
`hamstr-agent install` printed.

## Where it keeps things

| What | Where |
|---|---|
| Settings, device credentials (`config.json`, readable only by you) and `agent.log` | `~/Library/Application Support/hamstr-agent` (macOS), `%AppData%\hamstr-agent` (Windows), `~/.config/hamstr-agent` (Linux) |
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
