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
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/Lokkisanek/hamstr/agent/internal/agent"
	"github.com/Lokkisanek/hamstr/agent/internal/service"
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
  hamstr-agent install          Run in the background, starting automatically
  hamstr-agent uninstall        Stop running in the background
  hamstr-agent status           Show the last backup and what's next
  hamstr-agent snapshots        List backups stored on the server
  hamstr-agent unpair           Forget the server on this computer
  hamstr-agent version          Print the version

Files are kept in your user config folder; use --dir PATH or HAMSTR_AGENT_DIR
to use another one.
`

func main() {
	var err error
	if service.RunningAsService() {
		// Started by the Windows service manager, which also stops us.
		err = service.RunService(func(ctx context.Context) error {
			return run(ctx, os.Args[1:], os.Stdout)
		})
	} else {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		err = run(ctx, os.Args[1:], os.Stdout)
		stop()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

// takeDirFlag removes a global --dir PATH (or --dir=PATH) from args.
func takeDirFlag(args []string) ([]string, string) {
	var rest []string
	dir := ""
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--dir" && i+1 < len(args):
			dir = args[i+1]
			i++
		case strings.HasPrefix(a, "--dir="):
			dir = strings.TrimPrefix(a, "--dir=")
		default:
			rest = append(rest, a)
		}
	}
	return rest, dir
}

func run(ctx context.Context, args []string, out io.Writer) error {
	args, dir := takeDirFlag(args)
	if dir != "" {
		os.Setenv("HAMSTR_AGENT_DIR", dir)
	}
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(out, usage)
		return nil
	}
	dirs, err := agent.DefaultDirs()
	if err != nil {
		return err
	}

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
	case "install":
		return install(dirs, out)
	case "uninstall":
		return uninstall(dirs, out)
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
			if strings.Contains(r.Error, "not permitted") || strings.Contains(r.Error, "permission denied") {
				permissionHint(out)
			}
			return
		}
		line := fmt.Sprintf("  ✓ %s: %d files, %s, took %s", r.Path, r.Files, formatBytes(r.Bytes), formatDuration(r.Duration))
		if r.FileErrors > 0 {
			line += fmt.Sprintf(" (%d files or folders could not be read)", r.FileErrors)
		}
		fmt.Fprintln(out, line)
		if r.FileErrors > 0 {
			permissionHint(out)
		}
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
	logPath := fs.String("log", "", "write output to this file instead of the terminal")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *logPath != "" {
		lf, err := openLog(*logPath)
		if err != nil {
			return err
		}
		defer lf.Close()
		out = lf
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
	if *logPath != "" {
		fmt.Fprintf(out, "%s  Hamstr Agent %s started. Backing up every %s.\n", time.Now().Format(time.DateTime), version, cfg.BackupInterval())
	} else {
		fmt.Fprintf(out, "Hamstr Agent %s is running. Backing up every %s. Press Ctrl+C to stop.\n", version, cfg.BackupInterval())
	}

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
			fmt.Fprintf(out, "%s  Stopped.\n", time.Now().Format(time.DateTime))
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
	switch st, _ := service.Status(); st {
	case service.Running:
		fmt.Fprintf(out, "Running in the background (log: %s)\n", logFile(dirs))
	case service.Stopped:
		fmt.Fprintln(out, "Installed to run in the background, but not running right now")
	default:
		fmt.Fprintln(out, "Not running in the background. Start it with: hamstr-agent install")
	}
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
		case r.FileErrors > 0:
			fmt.Fprintf(tw, "%s\t%d\t%s\tok, %d unreadable\n", f, r.Files, formatBytes(r.Bytes), r.FileErrors)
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
	if st, _ := service.Status(); st != service.NotInstalled {
		if err := service.Uninstall(); err != nil {
			return fmt.Errorf("stop the background service first: %w", err)
		}
		fmt.Fprintln(out, "Stopped running in the background.")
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

func logFile(dirs agent.Dirs) string { return filepath.Join(dirs.Config, "agent.log") }

func install(dirs agent.Dirs, out io.Writer) error {
	cfg, err := agent.LoadConfig(dirs)
	if err != nil {
		return err
	}
	if err := service.Preflight(); err != nil {
		return err
	}
	// Keep the same backup identity when the service runs as another
	// account (Windows runs services as Local System).
	if cfg.Username == "" {
		cfg.Username = agent.CurrentUser()
		if err := agent.SaveConfig(dirs, cfg); err != nil {
			return err
		}
	}

	exe := filepath.Join(service.InstallDir(dirs.Config), service.ExeName)
	if err := service.CopyExecutable(exe); err != nil {
		return fmt.Errorf("copy hamstr-agent to %s: %w", exe, err)
	}
	spec := service.Spec{
		Exe:           exe,
		ConfigDir:     dirs.Config,
		PassConfigDir: runtime.GOOS == "windows" || os.Getenv("HAMSTR_AGENT_DIR") != "",
		LogFile:       logFile(dirs),
	}
	note, err := service.Install(spec)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Hamstr Agent now runs in the background and backs up every %s.\n", cfg.BackupInterval())
	fmt.Fprintln(out, note)
	fmt.Fprintln(out, "Log:", spec.LogFile)
	if len(cfg.Folders) == 0 {
		fmt.Fprintln(out, "It has nothing to back up yet. Add a folder with: hamstr-agent add PATH")
	}
	if runtime.GOOS == "darwin" {
		fmt.Fprintln(out)
		fmt.Fprintln(out, "macOS asks before background programs read Documents, Desktop, Downloads or iCloud Drive.")
		fmt.Fprintln(out, "If a backup reports unreadable files, allow it in System Settings → Privacy & Security →")
		fmt.Fprintln(out, "Full Disk Access: click +, press Cmd+Shift+G and paste:")
		fmt.Fprintln(out, " ", exe)
	}
	return nil
}

func uninstall(dirs agent.Dirs, out io.Writer) error {
	if err := service.Uninstall(); err != nil {
		return err
	}
	exe := filepath.Join(service.InstallDir(dirs.Config), service.ExeName)
	if self, err := os.Executable(); err == nil && self != exe {
		_ = os.Remove(exe)
	}
	fmt.Fprintln(out, "Hamstr Agent no longer runs in the background. Your settings and backups are kept.")
	return nil
}

func permissionHint(out io.Writer) {
	if runtime.GOOS != "darwin" {
		return
	}
	exe, _ := os.Executable()
	fmt.Fprintln(out, "    macOS may be blocking access. Allow hamstr-agent in System Settings →")
	fmt.Fprintln(out, "    Privacy & Security → Full Disk Access (click +, Cmd+Shift+G, paste):", exe)
}
