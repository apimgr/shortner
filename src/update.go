// --update command handling. See AI.md PART 22 "UPDATE COMMAND" for the
// subcommands, channel semantics, and exit codes, and AI.md PART 8
// "Server Binary Commands" for where this sits in the startup sequence.
// The self-update machinery itself lives in src/updater.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/apimgr/shortner/src/applog"
	"github.com/apimgr/shortner/src/common/pidfile"
	"github.com/apimgr/shortner/src/common/version"
	"github.com/apimgr/shortner/src/config"
	"github.com/apimgr/shortner/src/paths"
	"github.com/apimgr/shortner/src/updater"
)

// updateCheckTimeout bounds a manual update check/download so a hung
// mirror cannot leave an operator's terminal blocked indefinitely.
const updateCheckTimeout = 15 * time.Minute

// updateHelp is the --update --help text, matching AI.md PART 22 "Update
// Help Output". The trailing "Current:" block is filled in by
// printUpdateHelp.
// The updater entry points are indirected through package variables so
// tests can drive the check/install flows without a network call or a real
// binary replacement.
var (
	checkUpdate   = updater.CheckForUpdate
	installUpdate = func(ctx context.Context, release *updater.Release, dataDir, currentVersion string) error {
		return updater.DoUpdateWithRollback(ctx, release, dataDir, currentVersion, cliLang)
	}
	restartServer = updater.RestartService
)

// runUpdate dispatches --update [COMMAND] [ARG] and returns the process
// exit code: 0 for a successful update or "no update available", 1 for an
// error (AI.md PART 22 "Exit Codes").
func runUpdate(binaryName string, p paths.Paths, command, arg string) int {
	switch command {
	case "help", "--help", "-h":
		printUpdateHelp(binaryName, p)
		return 0
	case "check":
		return runUpdateCheck(binaryName, p)
	case "", "yes":
		// A bare `--update` is `--update yes` (AI.md PART 22 "Commands").
		return runUpdateInstall(binaryName, p)
	case "branch":
		return runUpdateBranch(binaryName, p, arg)
	default:
		fmt.Fprintln(os.Stderr, cliTF("cli.update.unknown", map[string]string{"binary_name": binaryName, "command": command}))
		return 1
	}
}

// loadUpdateConfig loads the merged configuration for the update
// subcommands. The channel is stored in server.yml or a server.d drop-in, per AI.md
// PART 22 and PART 5.
func loadUpdateConfig(p paths.Paths) (*config.Config, error) {
	return config.Load(p.ConfigFile, filepath.Join(p.DB, "server.db"))
}

// printUpdateHelp prints the update help and its "Current:" block. The
// "Latest" line is filled from the cached update state written by
// `--update check` and the update_check task — help output never makes a
// network call of its own, so it still works offline.
func printUpdateHelp(binaryName string, p paths.Paths) {
	fmt.Println(cliTF("cli.update.help", map[string]string{"binary_name": binaryName}))

	branch := updater.BranchStable
	if cfg, err := loadUpdateConfig(p); err == nil && cfg.Server.Update.Branch != "" {
		branch = cfg.Server.Update.Branch
	}
	fmt.Println(cliTF("cli.update.current", map[string]string{"version": version.String(), "branch": branch}))

	state := updater.LoadState(updater.StatePath(p.Data))
	if state.AvailableVersion != "" && state.AvailableVersion != version.String() {
		fmt.Println(cliTF("cli.update.latest", map[string]string{"version": state.AvailableVersion}))
	}
}

// checkForUpdate runs the channel check an operator asked for. The defer
// window is deliberately not applied: AI.md PART 22 "Defer Semantics"
// gates the scheduled task only — an explicit operator action always sees
// the true latest release.
func checkForUpdate(p paths.Paths) (*updater.Release, string, error) {
	cfg, err := loadUpdateConfig(p)
	if err != nil {
		return nil, "", err
	}
	branch := updater.NormalizeBranch(cfg.Server.Update.Branch)
	if branch == "" {
		branch = updater.BranchStable
	}

	ctx, cancel := context.WithTimeout(context.Background(), updateCheckTimeout)
	defer cancel()

	release, err := checkUpdate(ctx, version.String(), branch, version.Epoch())
	if err != nil {
		return nil, branch, err
	}
	return release, branch, nil
}

// recordUpdateState caches what the check found so `--status` and
// `--update --help` can report it without repeating the network call.
func recordUpdateState(p paths.Paths, branch string, release *updater.Release) {
	state := updater.LoadState(updater.StatePath(p.Data))
	state.Branch = branch
	state.CheckedAt = time.Now().UTC()
	if release == nil {
		state.AvailableVersion = ""
	} else {
		state.AvailableVersion = release.Version()
		state.NotifiedKey = release.Key()
	}
	_ = updater.SaveState(updater.StatePath(p.Data), state)
}

// runUpdateCheck implements `--update check`: report whether a newer
// release exists, without installing anything and without needing
// privileges.
func runUpdateCheck(binaryName string, p paths.Paths) int {
	release, branch, err := checkForUpdate(p)
	if err != nil {
		fmt.Fprintln(os.Stderr, cliTF("cli.error_detail", map[string]string{"binary_name": binaryName, "error": err.Error()}))
		return 1
	}
	recordUpdateState(p, branch, release)

	fmt.Println(cliTF("cli.update.check_current", map[string]string{"version": version.String(), "branch": branch}))
	if release == nil {
		fmt.Println(cliT("cli.update.none"))
		return 0
	}
	fmt.Println(cliTF("cli.update.available", map[string]string{"version": release.Version()}))
	fmt.Println(cliTF("cli.update.install_hint", map[string]string{"binary_name": binaryName}))
	return 0
}

// runUpdateInstall implements `--update yes`: check, download, verify,
// replace the binary, and restart the running service.
func runUpdateInstall(binaryName string, p paths.Paths) int {
	if err := updater.ManualUpdatePermission(); err != nil {
		fmt.Fprintln(os.Stderr, cliTF("cli.error_detail", map[string]string{"binary_name": binaryName, "error": err.Error()}))
		return 1
	}
	release, branch, err := checkForUpdate(p)
	if err != nil {
		fmt.Fprintln(os.Stderr, cliTF("cli.error_detail", map[string]string{"binary_name": binaryName, "error": err.Error()}))
		return 1
	}
	recordUpdateState(p, branch, release)

	if release == nil {
		fmt.Println(cliTF("cli.update.already_current", map[string]string{"binary_name": binaryName, "version": version.String(), "branch": branch}))
		return 0
	}

	fmt.Println(cliTF("cli.update.downloading", map[string]string{"version": release.Version(), "binary": updater.BinaryName()}))
	windowsService := updater.WindowsServiceInstall()
	ctx, cancel := context.WithTimeout(context.Background(), updateCheckTimeout)
	defer cancel()
	if err := installUpdate(ctx, release, p.Data, version.String()); err != nil {
		fmt.Fprintln(os.Stderr, cliTF("cli.error_detail", map[string]string{"binary_name": binaryName, "error": err.Error()}))
		return 1
	}
	fmt.Println(cliTF("cli.update.installed", map[string]string{"version": release.Version()}))

	// The new binary is only live once whatever is running the old one is
	// restarted. This process is the CLI, not the server, so re-executing
	// here would just re-run `--update`.
	running, _, err := pidfile.CheckPIDFile(p.PIDFile)
	if !windowsService && (err != nil || !running) {
		fmt.Println(cliT("cli.update.start_server"))
		return 0
	}
	fmt.Println(cliT("cli.update.restarting"))
	restartErr := error(nil)
	if windowsService {
		restartErr = updater.StartUpdateService()
	} else {
		restartErr = restartServer()
	}
	if err := restartErr; err != nil {
		if errors.Is(err, updater.ErrNoSupervisor) {
			fmt.Println(cliT("cli.update.start_server"))
			return 0
		}
		fmt.Fprintln(os.Stderr, cliTF("cli.update.restart_failed", map[string]string{"binary_name": binaryName, "error": err.Error()}))
		fmt.Fprintln(os.Stderr, cliT("cli.update.restart_manual"))
		return 1
	}
	if updater.HasPendingUpdate(release.Version()) {
		if err := updater.WaitUpdateReady(p.Data, release.Version(), 90*time.Second); err != nil {
			details := map[string]any{"previous_version": version.String(), "attempted_version": release.Version(), "failure_stage": "readiness", "reason": "candidate failed its 90-second readiness deadline"}
			if auditErr := writeUpdateAudit(p, "update.rollback_started", applog.SeverityError, details, applog.ResultFailure); auditErr != nil {
				fmt.Fprintln(os.Stderr, cliTF("cli.error_detail", map[string]string{"binary_name": binaryName, "error": auditErr.Error()}))
			}
			if restoreErr := updater.RestoreCurrentPendingUpdate(); restoreErr != nil {
				details["reason"] = "restore failed"
				_ = writeUpdateAudit(p, "update.rollback_failed", applog.SeverityError, details, applog.ResultFailure)
				fmt.Fprintln(os.Stderr, cliTF("cli.error_detail", map[string]string{"binary_name": binaryName, "error": fmt.Sprintf("%v; rollback failed: %v", err, restoreErr)}))
				return 1
			}
			if noticeErr := updater.WriteRollbackNotice(p.Data, updater.RollbackNotice{PreviousVersion: version.String(), AttemptedVersion: release.Version(), FailureStage: "readiness", Reason: "candidate failed its 90-second readiness deadline", Audited: true}); noticeErr != nil {
				_ = writeUpdateAudit(p, "update.rollback_failed", applog.SeverityError, map[string]any{"previous_version": version.String(), "attempted_version": release.Version(), "failure_stage": "readiness", "reason": "rollback notice could not be written"}, applog.ResultFailure)
				fmt.Fprintln(os.Stderr, cliTF("cli.error_detail", map[string]string{"binary_name": binaryName, "error": noticeErr.Error()}))
				return 1
			}
			if clearErr := updater.ClearPendingAfterRollbackForCurrent(p.Data, release.Version()); clearErr != nil {
				_ = writeUpdateAudit(p, "update.rollback_failed", applog.SeverityError, map[string]any{"previous_version": version.String(), "attempted_version": release.Version(), "failure_stage": "cleanup", "reason": "pending update cleanup failed"}, applog.ResultFailure)
				return 1
			}
			restartErr := error(nil)
			if windowsService {
				restartErr = updater.StartUpdateService()
			} else {
				restartErr = restartServer()
			}
			if restartErr != nil && !errors.Is(restartErr, updater.ErrNoSupervisor) {
				details["failure_stage"], details["reason"] = "restart", "restored binary could not be restarted"
				_ = writeUpdateAudit(p, "update.rollback_failed", applog.SeverityError, details, applog.ResultFailure)
				fmt.Fprintln(os.Stderr, cliTF("cli.update.restart_failed", map[string]string{"binary_name": binaryName, "error": restartErr.Error()}))
				return 1
			}
			if auditErr := writeUpdateAudit(p, "update.rollback_completed", applog.SeverityWarn, details, applog.ResultSuccess); auditErr != nil {
				fmt.Fprintln(os.Stderr, cliTF("cli.error_detail", map[string]string{"binary_name": binaryName, "error": auditErr.Error()}))
			}
			fmt.Fprintln(os.Stderr, cliTF("cli.error_detail", map[string]string{"binary_name": binaryName, "error": err.Error()}))
			return 1
		}
		if err := updater.FinalizeCurrentPendingUpdate(p.Data, release.Version()); err != nil {
			fmt.Fprintln(os.Stderr, cliTF("cli.error_detail", map[string]string{"binary_name": binaryName, "error": err.Error()}))
			return 1
		}
	}
	fmt.Println(cliT("cli.update.restarted"))
	return 0
}

func writeUpdateAudit(p paths.Paths, event string, severity applog.Severity, details map[string]any, result applog.Result) error {
	if err := os.MkdirAll(p.Logs, 0o700); err != nil {
		return err
	}
	audit, err := applog.NewAuditLogger(filepath.Join(p.Logs, config.AuditLogFilename(p.Config)))
	if err != nil {
		return err
	}
	writeErr := audit.Write(applog.Entry{Event: event, Category: "update", Severity: severity, Details: details, Result: result})
	closeErr := audit.Close()
	return errors.Join(writeErr, closeErr)
}

// runUpdateBranch implements `--update branch {stable|beta|devel}`,
// persisting the channel to its source configuration file. The CLI keeps no
// channel-side state.
func runUpdateBranch(binaryName string, p paths.Paths, name string) int {
	name = updater.NormalizeBranch(name)
	if name == "" {
		fmt.Fprintln(os.Stderr, cliTF("cli.update.branch_invalid", map[string]string{"binary_name": binaryName}))
		return 1
	}

	cfg, err := loadUpdateConfig(p)
	if err != nil {
		fmt.Fprintln(os.Stderr, cliTF("cli.error_detail", map[string]string{"binary_name": binaryName, "error": err.Error()}))
		return 1
	}
	if cfg.Server.Update.Branch == name {
		fmt.Println(cliTF("cli.update.branch_current", map[string]string{"branch": name}))
		return 0
	}

	cfg.Server.Update.Branch = name
	if err := config.Save(p.ConfigFile, cfg); err != nil {
		fmt.Fprintln(os.Stderr, cliTF("cli.error_detail", map[string]string{"binary_name": binaryName, "error": err.Error()}))
		return 1
	}
	fmt.Println(cliTF("cli.update.branch_set", map[string]string{"branch": name, "path": p.ConfigFile}))
	return 0
}
