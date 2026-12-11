// Command hamstr-agent backs up folders on this computer to a Hamstr server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/Lokkisanek/hamstr/agent/internal/agent"
)

// Set at build time with -ldflags "-X main.version=..."
var version = "dev"

const usage = `Hamstr Agent backs up folders on this computer to your Hamstr server.

Usage:
  hamstr-agent pair --server URL --code CODE [--name NAME]
                                Pair this computer (get the code in Hamstr: Devices, Pair a computer)
  hamstr-agent add PATH...      Back up these folders
  hamstr-agent remove PATH...   Stop backing up these folders (their backups are kept)
  hamstr-agent folders          List the folders that are backed up
  hamstr-agent backup           Back up all folders now
  hamstr-agent run [--every 1h] Keep running and back up on a schedule
  hamstr-agent status           Show the last backup and what's next
  hamstr-agent snapshots        List backups stored on the server
  hamstr-agent unpair           Forget the server on this computer
  hamstr-agent version          Print the version

Files are kept in your user config folder; set HAMSTR_AGENT_DIR to use another one.
`

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(out, usage)
		return nil
	}
	dirs, err := agent.DefaultDirs()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cmd, rest := args[0], args[1:]
	switch cmd {
	case "pair":
		return pair(ctx, dirs, rest, out)
	case "add":
		return changeFolders(dirs, rest, out, true)
	case "remove":
		return changeFolders(dirs, rest, out, false)
	case "folders":
		return folders(dirs, out)
	case "backup":
		return backupNow(ctx, dirs, out)
	case "run":
		return runScheduled(ctx, dirs, rest, out)
	case "status":
		return status(dirs, out)
	case "snapshots":
		return snapshots(ctx, dirs, out)
	case "unpair":
		return unpair(dirs, out)
	case "version":
		fmt.Fprintln(out, "hamstr-agent", version)
		return nil
	default:
		return fmt.Errorf("unknown command %q; run hamstr-agent help", cmd)
	}
}

func pair(ctx context.Context, dirs agent.Dirs, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("pair", flag.ContinueOnError)
	server := fs.String("server", "", "Hamstr server address, e.g. http://192.168.1.10:4267")
	code := fs.String("code", "", "pairing code from the Hamstr web UI")
	name := fs.String("name", "", "name for this computer (default: its hostname)")
	force := fs.Bool("force", false, "pair again even if already paired")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *server == "" || *code == "" {
		return errors.New("both --server and --code are needed")
	}
	if old, err := agent.LoadConfig(dirs); err == nil && !*force {
		return fmt.Errorf("already paired with %s as %q; use --force to pair again", old.Server, old.DeviceName)
	}

	fmt.Fprintf(out, "Pairing with %s…\n", *server)
	cfg, err := agent.Pair(ctx, agent.PairOptions{Server: *server, Code: *code, Name: *name})
	if err != nil {
		return err
	}
	// Keep the folder list when re-pairing.
	if old, err := agent.LoadConfig(dirs); err == nil {
		cfg.Folders, cfg.Interval = old.Folders, old.Interval
	}
	// Save first: the server shows the credentials only once.
	if err := agent.SaveConfig(dirs, cfg); err != nil {
		return err
	}
	_ = agent.SaveState(dirs, &agent.State{})
	if err := agent.Connect(ctx, dirs, cfg); err != nil {
		return fmt.Errorf("paired, but can't open the backup repository yet: %w", err)
	}

	fmt.Fprintf(out, "Paired as %q. Backups are encrypted on this computer before they are sent.\n", cfg.DeviceName)
	if len(cfg.Folders) == 0 {
		fmt.Fprintln(out, "Next: choose what to back up, for example: hamstr-agent add ~/Documents")
	}
	return nil
}

func changeFolders(dirs agent.Dirs, paths []string, out io.Writer, add bool) error {
	if len(paths) == 0 {
		return errors.New("give at least one folder")
	}
	cfg, err := agent.LoadConfig(dirs)
	if err != nil {
		return err
	}
	if add {
		added, err := cfg.AddFolders(paths...)
		if len(added) > 0 {
			if serr := agent.SaveConfig(dirs, cfg); serr != nil {
				return serr
			}
		}
		for _, p := range added {
			fmt.Fprintln(out, "Added", p)
		}
		return err
	}
	removed := cfg.RemoveFolders(paths...)
	if len(removed) == 0 {
		return errors.New("none of those folders were being backed up")
	}
	if err := agent.SaveConfig(dirs, cfg); err != nil {
		return err
	}
	for _, p := range removed {
		fmt.Fprintln(out, "Removed", p, "(its backups stay on the server)")
	}
	return nil
}

func folders(dirs agent.Dirs, out io.Writer) error {
	cfg, err := agent.LoadConfig(dirs)
	if err != nil {
		return err
	}
	if len(cfg.Folders) == 0 {
		fmt.Fprintln(out, "No folders yet. Add one with: hamstr-agent add PATH")
		return nil
	}
	for _, f := range cfg.Folders {
		fmt.Fprintln(out, f)
	}
	return nil
}

// backupOnce runs one backup and records it in the state file.
func backupOnce(ctx context.Context, dirs agent.Dirs, cfg *agent.Config, out io.Writer) error {
	started := time.Now().UTC()
	fmt.Fprintf(out, "%s  Backing up %d folder(s) to %s\n", started.Local().Format(time.DateTime), len(cfg.Folders), cfg.Server)
	results, err := agent.Backup(ctx, dirs, cfg, func(r agent.FolderResult) {
		if r.Error != "" {
			fmt.Fprintf(out, "  ✗ %s: %s\n", r.Path, r.Error)
			return
		}
		line := fmt.Sprintf("  ✓ %s: %d files, %s, took %s", r.Path, r.Files, formatBytes(r.Bytes), formatDuration(r.Duration))
		if r.FileErrors > 0 {
			line += fmt.Sprintf(" (%d files could not be read)", r.FileErrors)
		}
		fmt.Fprintln(out, line)
	})

	state, lerr := agent.LoadState(dirs)
	if lerr == nil {
		state.Record(started, results, err)
		if serr := agent.SaveState(dirs, state); serr != nil {
			fmt.Fprintln(out, "  warning: can't save status:", serr)
		}
	}
	if err != nil {
		return err
	}
	for _, r := range results {
		if r.Error != "" {
			return errors.New("some folders could not be backed up")
		}
	}
	return nil
}

func backupNow(ctx context.Context, dirs agent.Dirs, out io.Writer) error {
	cfg, err := agent.LoadConfig(dirs)
	if err != nil {
		return err
	}
	return backupOnce(ctx, dirs, cfg, out)
}

func runScheduled(ctx context.Context, dirs agent.Dirs, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	every := fs.Duration("every", 0, "how often to back up, e.g. 30m or 6h (default 1h, or the saved value)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := agent.LoadConfig(dirs)
	if err != nil {
		return err
	}
	if *every > 0 {
		if *every < agent.MinInterval {
			return fmt.Errorf("--every must be at least %s", agent.MinInterval)
		}
		cfg.Interval = every.String()
		if err := agent.SaveConfig(dirs, cfg); err != nil {
			return err
		}
	}
	fmt.Fprintf(out, "Hamstr Agent %s is running. Backing up every %s. Press Ctrl+C to stop.\n", version, cfg.BackupInterval())

	for {
		// Reload so `hamstr-agent add` takes effect without a restart.
		if fresh, err := agent.LoadConfig(dirs); err == nil {
			cfg = fresh
		}
		state, err := agent.LoadState(dirs)
		if err != nil {
			return err
		}
		wait := time.Until(state.NextRun(cfg.BackupInterval()))
		if wait <= 0 {
			if len(cfg.Folders) == 0 {
				fmt.Fprintln(out, "No folders to back up yet. Add one with: hamstr-agent add PATH")
				wait = time.Minute
			} else {
				if err := backupOnce(ctx, dirs, cfg, out); err != nil && ctx.Err() == nil {
					fmt.Fprintln(out, "  Backup failed:", err)
				}
				continue
			}
		}
		select {
		case <-ctx.Done():
			fmt.Fprintln(out, "Stopped.")
			return nil
		case <-time.After(min(wait, time.Minute)):
		}
	}
}

func status(dirs agent.Dirs, out io.Writer) error {
	cfg, err := agent.LoadConfig(dirs)
	if err != nil {
		return err
	}
	state, err := agent.LoadState(dirs)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Paired with %s as %q\n", cfg.Server, cfg.DeviceName)
	fmt.Fprintf(out, "Backs up every %s\n", cfg.BackupInterval())
	switch {
	case state.LastRun.IsZero():
		fmt.Fprintln(out, "No backup yet.")
	case state.LastError != "":
		fmt.Fprintf(out, "Last backup %s failed: %s\n", ago(state.LastRun), state.LastError)
		if !state.LastSuccess.IsZero() {
			fmt.Fprintf(out, "Last good backup: %s\n", ago(state.LastSuccess))
		}
	default:
		fmt.Fprintf(out, "Last backup: %s, all good\n", ago(state.LastRun))
	}
	if len(cfg.Folders) == 0 {
		fmt.Fprintln(out, "No folders yet. Add one with: hamstr-agent add PATH")
		return nil
	}
	results := map[string]agent.FolderResult{}
	for _, r := range state.Folders {
		results[r.Path] = r
	}
	fmt.Fprintln(out)
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "FOLDER\tFILES\tSIZE\tRESULT")
	for _, f := range cfg.Folders {
		r, ok := results[f]
		switch {
		case !ok:
			fmt.Fprintf(tw, "%s\t\t\tnot backed up yet\n", f)
		case r.Error != "":
			fmt.Fprintf(tw, "%s\t\t\tfailed: %s\n", f, r.Error)
		default:
			fmt.Fprintf(tw, "%s\t%d\t%s\tok\n", f, r.Files, formatBytes(r.Bytes))
		}
	}
	return tw.Flush()
}

func snapshots(ctx context.Context, dirs agent.Dirs, out io.Writer) error {
	cfg, err := agent.LoadConfig(dirs)
	if err != nil {
		return err
	}
	list, err := agent.ListSnapshots(ctx, dirs, cfg)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		fmt.Fprintln(out, "No backups on the server yet.")
		return nil
	}
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "TIME\tFOLDER\tFILES\tSIZE")
	for _, s := range list {
		fmt.Fprintf(tw, "%s\t%s\t%d\t%s\n", s.Time.Local().Format(time.DateTime), s.Path, s.Files, formatBytes(s.Bytes))
	}
	return tw.Flush()
}

func unpair(dirs agent.Dirs, out io.Writer) error {
	cfg, err := agent.LoadConfig(dirs)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dirs.Config); err != nil {
		return err
	}
	_ = os.RemoveAll(dirs.Cache)
	fmt.Fprintf(out, "Forgot %s on this computer. To revoke its access, remove %q in Hamstr: Devices.\n", cfg.Server, cfg.DeviceName)
	return nil
}

func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h ago", int(d.Hours()))
	default:
		return t.Local().Format("2 Jan 2006 15:04")
	}
}

func formatDuration(d time.Duration) string {
	if d < time.Second {
		return "under a second"
	}
	return d.Round(time.Second).String()
}

func formatBytes(n int64) string {
	const unit = 1000
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "kMGTPE"[exp])
}
