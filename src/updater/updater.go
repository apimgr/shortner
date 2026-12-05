// Package updater implements the self-update machinery of AI.md PART 22
// "UPDATE COMMAND": GitHub Releases lookup for the stable/beta/devel
// channels, the `defer_days` eligibility window, SHA-256 verified
// downloads, and the platform-specific binary replacement/restart that
// `--update yes` and the `update_check` scheduler task both drive.
package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/apimgr/shortner/src/common/i18n"
)

// repoOwner/repoName address the GitHub repository releases are published
// to. They are the frozen `{project_org}`/`{project_name}` values from
// IDEA.md "Project variables".
const (
	repoOwner = "apimgr"
	repoName  = "shortner"
)

// Release channels, per AI.md PART 22 "Update Branches".
const (
	BranchStable          = "stable"
	BranchBeta            = "beta"
	BranchDevel           = "devel"
	maxUpdateBinarySize   = 512 << 20
	maxStagedMetadataSize = 4 << 10
	maxChecksumFileSize   = 1 << 20
)

// DevelTag is the rolling pre-release tag of the `devel` channel: a single
// release that is deleted and recreated nightly, so its publish time — not
// its tag — decides whether a newer build exists.
const DevelTag = "devel"

// Branches lists every valid `server.update.branch` value, most stable
// first.
var Branches = []string{BranchStable, BranchBeta, BranchDevel}

// ValidBranch reports whether name is one of the three release channels.
func ValidBranch(name string) bool {
	return NormalizeBranch(name) != ""
}

// NormalizeBranch converts documented legacy names to the canonical name.
func NormalizeBranch(name string) string {
	switch strings.TrimSpace(name) {
	case BranchStable:
		return BranchStable
	case BranchBeta:
		return BranchBeta
	case BranchDevel, "daily", "rolling", "dev", "development":
		return BranchDevel
	default:
		return ""
	}
}

// apiBaseURL is the GitHub API root. It is a variable so tests can point
// the whole package at an httptest server instead of the network.
var apiBaseURL = "https://api.github.com"

// httpClient is used for both the API calls and the asset downloads. The
// timeout is generous enough for a multi-megabyte binary on a slow link
// but still bounded, so a hung mirror can never wedge a scheduler run.
var httpClient = &http.Client{Timeout: 10 * time.Minute}

var replaceStagedBinary = replaceBinary
var restartStagedBinary = restartSelf

// ErrNoAsset is returned when a release carries no binary for this
// platform, which is a release-publishing problem rather than a transient
// network error.
var ErrNoAsset = errors.New("updater: release has no binary for this platform")

// Release is one GitHub release, decoded from the Releases API.
type Release struct {
	TagName     string    `json:"tag_name"`
	Prerelease  bool      `json:"prerelease"`
	PublishedAt time.Time `json:"published_at"`
	Assets      []Asset   `json:"assets"`
}

// Asset is one downloadable file attached to a release.
type Asset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

// Version returns the human label for this release: the tag for a normal
// release, and "devel (published ...)" for the rolling devel tag, whose
// tag alone never changes.
func (r Release) Version() string {
	if r.TagName == DevelTag {
		return fmt.Sprintf("%s (published %s)", DevelTag, r.PublishedAt.UTC().Format(time.RFC3339))
	}
	return r.TagName
}

// Key returns a stable per-version identity used to fire the "update
// available" notification exactly once per version (AI.md PART 22
// "Surfacing rules"). The rolling devel tag is keyed by publish time
// because every nightly rebuild reuses the tag.
func (r Release) Key() string {
	if r.TagName == DevelTag {
		return DevelTag + "@" + r.PublishedAt.UTC().Format(time.RFC3339)
	}
	return r.TagName
}

// CheckForUpdate returns the newest release on branch that is newer than
// the running build, or nil when the running build is current. It is the
// unfiltered check behind `--update check` / `--update yes`, which per
// AI.md PART 22 "Defer Semantics" always see the true latest release.
//
// buildEpoch is the caller's own embedded build timestamp (version.Epoch),
// needed to detect a newer nightly on the rolling `devel` tag.
func CheckForUpdate(ctx context.Context, currentVersion, branch string, buildEpoch int64) (*Release, error) {
	return checkForUpdate(ctx, currentVersion, branch, buildEpoch, 0, time.Now().UTC())
}

// CheckEligible is CheckForUpdate restricted to releases that have already
// aged past deferDays, per AI.md PART 22 "Defer Semantics". Only the
// scheduled `update_check` task uses it — the defer window gates the task
// alone, never an explicit operator action.
func CheckEligible(ctx context.Context, currentVersion, branch string, buildEpoch int64, deferDays int, now time.Time) (*Release, error) {
	return checkForUpdate(ctx, currentVersion, branch, buildEpoch, deferDays, now)
}

// checkForUpdate fetches the candidate releases for branch and selects the
// newest eligible one.
func checkForUpdate(ctx context.Context, currentVersion, branch string, buildEpoch int64, deferDays int, now time.Time) (*Release, error) {
	branch = NormalizeBranch(branch)
	if branch == "" {
		return nil, errors.New("updater: invalid update channel")
	}
	releases, err := fetchReleases(ctx, branch, deferDays)
	if err != nil {
		return nil, err
	}
	return Select(releases, currentVersion, branch, buildEpoch, deferDays, now), nil
}

// fetchReleases retrieves the release candidates for branch. The stable
// channel with no defer window can use the single-release `latest`
// endpoint; every other combination needs the full list, because the
// newest release may be ineligible (deferred) or belong to a different
// channel.
//
// HTTP 404 means the repository has published no matching release yet —
// per AI.md PART 22, that is "no updates available", not an error.
func fetchReleases(ctx context.Context, branch string, deferDays int) (releases []Release, resultErr error) {
	url := apiBaseURL + "/repos/" + repoOwner + "/" + repoName + "/releases"
	single := branch == BranchStable && deferDays == 0
	if single {
		url += "/latest"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github.v3+json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("updater: close releases response: %w", err))
		}
	}()

	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("updater: GitHub API error: %d", resp.StatusCode)
	}

	if single {
		var release Release
		if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
			return nil, err
		}
		return []Release{release}, nil
	}

	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		return nil, err
	}
	return releases, nil
}

// Select picks the newest release from releases (GitHub returns them
// newest-first) that belongs to branch, is newer than the running build,
// and has aged past deferDays. It returns nil when nothing qualifies.
//
// Walking stops at the running version: a release list is ordered, so
// anything past the entry matching currentVersion is older and selecting
// it would silently downgrade the binary.
func Select(releases []Release, currentVersion, branch string, buildEpoch int64, deferDays int, now time.Time) *Release {
	branch = NormalizeBranch(branch)
	if branch == "" {
		return nil
	}
	runningPublishedAt := time.Unix(buildEpoch, 0).UTC()
	if buildEpoch <= 0 {
		runningPublishedAt = time.Time{}
	}
	for _, release := range releases {
		if release.TagName == currentVersion && release.TagName != DevelTag {
			runningPublishedAt = release.PublishedAt
			break
		}
	}
	for i := range releases {
		r := releases[i]
		if !matchesBranch(r, branch) {
			continue
		}
		if r.TagName == DevelTag {
			// The rolling tag is recreated nightly. Its release is newer only
			// after the one-hour publication delay beyond the running build.
			if runningPublishedAt.IsZero() || !r.PublishedAt.After(runningPublishedAt.Add(time.Hour)) {
				continue
			}
			return &r
		}
		if r.TagName == currentVersion {
			return nil
		}
		if !Eligible(r, deferDays, now) {
			continue
		}
		return &r
	}
	return nil
}

// Eligible reports whether r has been public long enough to be adopted,
// per AI.md PART 22: "a release is eligible only once
// now - published_at >= defer_days". A release with no publish date cannot
// be gated, so it is treated as eligible.
func Eligible(r Release, deferDays int, now time.Time) bool {
	if deferDays <= 0 || r.PublishedAt.IsZero() {
		return true
	}
	return now.UTC().Sub(r.PublishedAt.UTC()) >= time.Duration(deferDays)*24*time.Hour
}

// matchesBranch implements the cumulative channels of AI.md PART 22
// "Channel Semantics": each channel also accepts every release from all
// more-stable channels, so a beta or devel user is never left older than a
// stable release.
func matchesBranch(r Release, branch string) bool {
	branch = NormalizeBranch(branch)
	// Stable releases match every channel.
	if !r.Prerelease {
		return true
	}
	isBeta := strings.HasSuffix(r.TagName, "-beta")
	isDevel := r.TagName == DevelTag
	switch branch {
	case BranchBeta:
		return isBeta
	case BranchDevel:
		return isBeta || isDevel
	default:
		return false
	}
}

// DoUpdate downloads release's binary for this platform, verifies it
// against the release's sha256.txt, and replaces the running executable.
// It does not restart anything — see Restart.
func DoUpdate(ctx context.Context, release *Release, outputLanguage ...string) (returnErr error) {
	return doUpdate(ctx, release, "", "", false, outputLanguage...)
}

// DoUpdateWithRollback verifies and installs a manual update after preserving
// the current executable and pending readiness record required by PART 22.
func DoUpdateWithRollback(ctx context.Context, release *Release, dataDir, currentVersion string, outputLanguage ...string) (returnErr error) {
	if strings.TrimSpace(dataDir) == "" || strings.TrimSpace(currentVersion) == "" {
		return errors.New("updater: rollback data directory and current version are required")
	}
	return doUpdate(ctx, release, dataDir, currentVersion, true, outputLanguage...)
}

func doUpdate(ctx context.Context, release *Release, dataDir, currentVersion string, snapshot bool, outputLanguage ...string) (returnErr error) {
	lang := i18n.CLILanguage("", "")
	if len(outputLanguage) > 0 {
		lang = i18n.Resolve(outputLanguage[0])
	}
	assetName := BinaryName()
	downloadURL, expectedSize, err := binaryAsset(release, assetName)
	if err != nil {
		return err
	}

	tempDir, err := createUpdateTempDir()
	if err != nil {
		return err
	}
	defer func() {
		if err := os.RemoveAll(tempDir); err != nil {
			returnErr = errors.Join(returnErr, fmt.Errorf("updater: remove temporary directory: %w", err))
		}
	}()
	tmpFile, err := os.CreateTemp(tempDir, repoName+"-update-*")
	if err != nil {
		return fmt.Errorf("updater: create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	// The per-update directory is removed on every error path. A successful
	// replacement renames the file away first, so removal only clears it.
	defer func() {
		if err := os.Remove(tmpPath); err != nil && !os.IsNotExist(err) {
			returnErr = errors.Join(returnErr, fmt.Errorf("updater: remove temporary download: %w", err))
		}
	}()

	if err := downloadExpectedSize(ctx, downloadURL, tmpFile, expectedSize); err != nil {
		return errors.Join(err, tmpFile.Close())
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("updater: close temp file: %w", err)
	}

	// Checksum verification is mandatory (AI.md PART 22 "Update Checksum
	// Verification") — an unverified binary is never installed.
	expectedHash, err := fetchExpectedChecksum(ctx, release, assetName)
	if err != nil {
		return fmt.Errorf("updater: fetch checksum: %w", err)
	}
	if err := verifyChecksum(tmpPath, expectedHash); err != nil {
		return err
	}

	if runtime.GOOS != "windows" {
		if err := os.Chmod(tmpPath, 0o755); err != nil {
			return fmt.Errorf("updater: set permissions: %w", err)
		}
	}

	currentPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("updater: locate executable: %w", err)
	}
	currentPath, err = filepath.EvalSymlinks(currentPath)
	if err != nil {
		return fmt.Errorf("updater: resolve symlinks: %w", err)
	}
	protectedCopy, err := verifiedStagedCopy(tmpPath, filepath.Dir(currentPath), expectedHash, expectedSize)
	if err != nil {
		return fmt.Errorf("updater: stage verified binary beside install: %w", err)
	}
	defer func() {
		if err := os.Remove(protectedCopy); err != nil && !errors.Is(err, os.ErrNotExist) {
			returnErr = errors.Join(returnErr, fmt.Errorf("updater: remove protected update staging file: %w", err))
		}
	}()
	if snapshot {
		if err := PreparePendingUpdate(currentPath, dataDir, currentVersion, release.Version()); err != nil {
			return fmt.Errorf("updater: prepare pending update: %w", err)
		}
		if err := WriteUpdateAttempt(dataDir, release.Version()); err != nil {
			_ = os.Remove(pendingPath(currentPath))
			_ = os.Remove(currentPath + ".previous")
			return fmt.Errorf("updater: write update attempt marker: %w", err)
		}
	}
	serviceStopped := false
	if snapshot && WindowsServiceInstall() {
		if err := StopUpdateService(); err != nil {
			if snapshot {
				_ = os.Remove(pendingPath(currentPath))
				_ = os.Remove(currentPath + ".previous")
				_ = os.Remove(updateMarker(dataDir, release.Version(), ".attempt"))
			}
			return fmt.Errorf("updater: stop Windows service before replacement: %w", err)
		}
		serviceStopped = true
	}
	if err := replaceBinary(currentPath, protectedCopy, lang); err != nil {
		if snapshot {
			_ = os.Remove(pendingPath(currentPath))
			_ = os.Remove(currentPath + ".previous")
			_ = os.Remove(updateMarker(dataDir, release.Version(), ".attempt"))
		}
		if serviceStopped {
			if startErr := StartUpdateService(); startErr != nil {
				return errors.Join(err, fmt.Errorf("updater: restart Windows service after failed replacement: %w", startErr))
			}
		}
		return err
	}
	if snapshot {
		state := LoadState(StatePath(dataDir))
		state.PendingPreviousVersion = currentVersion
		state.PendingInstalledVersion = release.Version()
		if err := SaveState(StatePath(dataDir), state); err != nil {
			if serviceStopped {
				if startErr := StartUpdateService(); startErr != nil {
					return errors.Join(fmt.Errorf("updater: record pending installed version: %w", err), fmt.Errorf("updater: restart Windows service: %w", startErr))
				}
			}
			return fmt.Errorf("updater: record pending installed version: %w", err)
		}
	}
	return nil
}

func createUpdateTempDir() (string, error) {
	tmpRoot := os.Getenv("TMPDIR")
	if tmpRoot == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("updater: resolve home directory for temp files: %w", err)
		}
		tmpRoot = filepath.Join(home, ".local", "tmp")
	}
	tempRoot := filepath.Join(tmpRoot, repoOwner)
	if err := os.MkdirAll(tempRoot, 0o700); err != nil {
		return "", fmt.Errorf("updater: create temp root: %w", err)
	}
	info, err := os.Lstat(tempRoot)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("updater: project temp root is missing or unsafe")
	}
	if err := os.Chmod(tempRoot, 0o700); err != nil {
		return "", fmt.Errorf("updater: secure project temp root: %w", err)
	}
	dir, err := os.MkdirTemp(tempRoot, repoName+"-")
	if err != nil {
		return "", fmt.Errorf("updater: create temp directory: %w", err)
	}
	return dir, nil
}

// StageUpdate downloads and verifies an update into dataDir/update without
// replacing the running executable. The service account may write this
// directory; root must independently fetch the official checksum before use.
func StageUpdate(ctx context.Context, release *Release, dataDir string) error {
	if HasAnyPendingUpdate() {
		return errors.New("updater: cannot stage a new version while a prior update is pending")
	}
	assetName := BinaryName()
	downloadURL, expectedSize, err := binaryAsset(release, assetName)
	if err != nil {
		return err
	}
	dir := filepath.Join(dataDir, "update")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("updater: create staging directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, repoName+".new-*")
	if err != nil {
		return fmt.Errorf("updater: create staged binary: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()
	if err := downloadExpectedSize(ctx, downloadURL, tmp, expectedSize); err != nil {
		return errors.Join(err, tmp.Close())
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("updater: close staged binary: %w", err)
	}
	expected, err := fetchExpectedChecksum(ctx, release, assetName)
	if err != nil {
		return fmt.Errorf("updater: fetch checksum: %w", err)
	}
	if err := verifyChecksum(tmpPath, expected); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(tmpPath, 0o755); err != nil {
			return fmt.Errorf("updater: set staged permissions: %w", err)
		}
	}
	stagedPath := filepath.Join(dir, repoName+".new")
	if err := os.Rename(tmpPath, stagedPath); err != nil {
		return fmt.Errorf("updater: stage binary: %w", err)
	}
	metadata, err := json.Marshal(struct {
		TagName string `json:"tag_name"`
	}{release.TagName})
	if err != nil {
		return err
	}
	metadata = append(metadata, '\n')
	if err := os.WriteFile(filepath.Join(dir, "release.json"), metadata, 0o600); err != nil {
		_ = os.Remove(stagedPath)
		return fmt.Errorf("updater: write staged metadata: %w", err)
	}
	return nil
}

// ApplyStaged independently resolves the staged tag from the official
// GitHub API, verifies the binary against that release's checksum, replaces
// the current executable, removes writable staging data, and re-executes.
func ApplyStaged(ctx context.Context, dataDir, currentVersion, branch string, buildEpoch int64, outputLanguage ...string) error {
	lang := i18n.CLILanguage("", "")
	if len(outputLanguage) > 0 {
		lang = i18n.Resolve(outputLanguage[0])
	}
	dir := filepath.Join(dataDir, "update")
	stagedPath := filepath.Join(dir, repoName+".new")
	metadataPath := filepath.Join(dir, "release.json")
	fail := func(err error) error {
		_ = os.RemoveAll(dir)
		return err
	}
	metadata, err := readStagedMetadata(metadataPath)
	if err != nil {
		return fail(fmt.Errorf("updater: read staged release metadata: %w", err))
	}
	var staged struct {
		TagName string `json:"tag_name"`
	}
	if err := json.Unmarshal(metadata, &staged); err != nil || strings.TrimSpace(staged.TagName) == "" || strings.ContainsAny(staged.TagName, "/\\") {
		return fail(errors.New("updater: staged release metadata is invalid"))
	}
	release, err := fetchReleaseByTag(ctx, staged.TagName)
	if err != nil {
		return fail(fmt.Errorf("updater: verify staged release: %w", err))
	}
	candidate, err := CheckForUpdate(ctx, currentVersion, branch, buildEpoch)
	if err != nil {
		return fail(fmt.Errorf("updater: verify staged version: %w", err))
	}
	if candidate == nil || candidate.TagName != release.TagName {
		return fail(errors.New("updater: staged release is not newer than the running version"))
	}
	checksum, err := fetchExpectedChecksum(ctx, release, BinaryName())
	if err != nil {
		return fail(fmt.Errorf("updater: fetch official checksum: %w", err))
	}
	currentPath, err := os.Executable()
	if err != nil {
		return fail(fmt.Errorf("updater: locate executable: %w", err))
	}
	currentPath, err = filepath.EvalSymlinks(currentPath)
	if err != nil {
		return fail(fmt.Errorf("updater: resolve executable: %w", err))
	}
	_, expectedSize, err := binaryAsset(release, BinaryName())
	if err != nil {
		return fail(err)
	}
	verifiedPath, err := verifiedStagedCopy(stagedPath, filepath.Dir(currentPath), checksum, expectedSize)
	if err != nil {
		return fail(err)
	}
	defer func() { _ = os.Remove(verifiedPath) }()
	if err := os.RemoveAll(dir); err != nil {
		return fail(fmt.Errorf("updater: remove staged data: %w", err))
	}
	statePath := StatePath(dataDir)
	state := LoadState(statePath)
	state.PendingInstalledVersion = release.Version()
	state.PendingPreviousVersion = currentVersion
	if err := SaveState(statePath, state); err != nil {
		return fail(fmt.Errorf("updater: record installed update: %w", err))
	}
	clearPending := func() {
		state.PendingInstalledVersion = ""
		state.PendingPreviousVersion = ""
		_ = SaveState(statePath, state)
	}
	if err := PreparePendingUpdate(currentPath, dataDir, currentVersion, release.Version()); err != nil {
		clearPending()
		return fmt.Errorf("updater: prepare pending update: %w", err)
	}
	if err := replaceStagedBinary(currentPath, verifiedPath, lang); err != nil {
		clearPending()
		_ = os.Remove(pendingPath(currentPath))
		_ = os.Remove(currentPath + ".previous")
		return fail(err)
	}
	oldAttempt := os.Getenv(updateAttemptEnvironment())
	if err := os.Setenv(updateAttemptEnvironment(), release.Version()); err != nil {
		return fmt.Errorf("updater: set update attempt marker: %w", err)
	}
	if err := restartStagedBinary(); err != nil {
		if oldAttempt == "" {
			_ = os.Unsetenv(updateAttemptEnvironment())
		} else {
			_ = os.Setenv(updateAttemptEnvironment(), oldAttempt)
		}
		return err
	}
	if oldAttempt == "" {
		_ = os.Unsetenv(updateAttemptEnvironment())
	} else {
		_ = os.Setenv(updateAttemptEnvironment(), oldAttempt)
	}
	return nil
}

func readStagedMetadata(path string) ([]byte, error) {
	file, err := openStagedFile(path)
	if err != nil {
		return nil, fmt.Errorf("updater: read staged release metadata: %w", err)
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxStagedMetadataSize {
		return nil, errors.New("updater: staged release metadata is not a small regular file")
	}
	metadata, err := io.ReadAll(io.LimitReader(file, maxStagedMetadataSize+1))
	if err != nil {
		return nil, fmt.Errorf("updater: read staged release metadata: %w", err)
	}
	if len(metadata) > maxStagedMetadataSize {
		return nil, errors.New("updater: staged release metadata exceeds size limit")
	}
	return metadata, nil
}

func verifiedStagedCopy(stagedPath, destinationDir, expectedChecksum string, expectedSize int64) (string, error) {
	staged, err := openStagedFile(stagedPath)
	if err != nil {
		return "", fmt.Errorf("updater: open staged binary safely: %w", err)
	}
	defer func() { _ = staged.Close() }()
	info, err := staged.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("updater: staged binary is not a regular file")
	}
	if expectedSize <= 0 || expectedSize > maxUpdateBinarySize {
		return "", errors.New("updater: official release binary size is outside the accepted range")
	}
	if info.Size() != expectedSize {
		return "", fmt.Errorf("updater: staged binary size %d does not match official release size %d", info.Size(), expectedSize)
	}
	tmp, err := os.CreateTemp(destinationDir, repoName+"-verified-update-*")
	if err != nil {
		return "", fmt.Errorf("updater: create privileged update copy: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpPath) }
	written, err := io.Copy(tmp, io.LimitReader(staged, expectedSize+1))
	if err != nil {
		_ = tmp.Close()
		cleanup()
		return "", fmt.Errorf("updater: copy staged binary: %w", err)
	}
	if written != expectedSize {
		_ = tmp.Close()
		cleanup()
		return "", errors.New("updater: staged binary changed size while copying")
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return "", fmt.Errorf("updater: sync privileged update copy: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return "", fmt.Errorf("updater: close privileged update copy: %w", err)
	}
	if err := verifyChecksum(tmpPath, expectedChecksum); err != nil {
		cleanup()
		return "", err
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(tmpPath, 0o755); err != nil {
			cleanup()
			return "", fmt.Errorf("updater: set privileged update permissions: %w", err)
		}
	}
	return tmpPath, nil
}

func binaryAsset(release *Release, name string) (string, int64, error) {
	if release != nil {
		for _, asset := range release.Assets {
			if asset.Name != name {
				continue
			}
			if asset.BrowserDownloadURL == "" || asset.Size <= 0 || asset.Size > maxUpdateBinarySize {
				return "", 0, fmt.Errorf("updater: release binary asset has invalid size or URL: %s", name)
			}
			return asset.BrowserDownloadURL, asset.Size, nil
		}
	}
	return "", 0, fmt.Errorf("%w: %s/%s", ErrNoAsset, runtime.GOOS, runtime.GOARCH)
}

func downloadExpectedSize(ctx context.Context, url string, dst io.Writer, expectedSize int64) error {
	if expectedSize <= 0 || expectedSize > maxUpdateBinarySize {
		return errors.New("updater: release binary size is outside the accepted range")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("updater: download failed: %d", resp.StatusCode)
	}
	if resp.ContentLength >= 0 && resp.ContentLength != expectedSize {
		return fmt.Errorf("updater: download size %d does not match release size %d", resp.ContentLength, expectedSize)
	}
	written, err := io.Copy(dst, io.LimitReader(resp.Body, expectedSize+1))
	if err != nil {
		return fmt.Errorf("updater: download: %w", err)
	}
	if written != expectedSize {
		return fmt.Errorf("updater: download size %d does not match release size %d", written, expectedSize)
	}
	return nil
}

func fetchReleaseByTag(ctx context.Context, tag string) (*Release, error) {
	url := apiBaseURL + "/repos/" + repoOwner + "/" + repoName + "/releases/tags/" + url.PathEscape(tag)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github.v3+json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("updater: GitHub release lookup failed: %d", resp.StatusCode)
	}
	var release Release
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return nil, err
	}
	return &release, nil
}

// download streams url into dst.
func download(ctx context.Context, url string, dst io.Writer) (resultErr error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("updater: close download response: %w", err))
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("updater: download failed: %d", resp.StatusCode)
	}
	written, err := io.Copy(dst, io.LimitReader(resp.Body, maxChecksumFileSize+1))
	if err != nil {
		return fmt.Errorf("updater: download: %w", err)
	}
	if written > maxChecksumFileSize {
		return errors.New("updater: checksum file exceeds size limit")
	}
	return nil
}

// BinaryName returns the release asset name for this platform, matching
// the Makefile's release naming ("{project_name}-{os}-{arch}").
func BinaryName() string {
	name := repoName + "-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

// fetchExpectedChecksum downloads the release's sha256.txt asset and
// returns the hash recorded for assetName.
func fetchExpectedChecksum(ctx context.Context, release *Release, assetName string) (string, error) {
	var checksumsURL string
	for _, asset := range release.Assets {
		if asset.Name == "sha256.txt" {
			checksumsURL = asset.BrowserDownloadURL
			break
		}
	}
	if checksumsURL == "" {
		return "", errors.New("release has no sha256.txt asset")
	}

	var buf strings.Builder
	if err := download(ctx, checksumsURL, &buf); err != nil {
		return "", err
	}

	// Each line is "{sha256}  {filename}".
	for _, line := range strings.Split(buf.String(), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[1] == assetName {
			return fields[0], nil
		}
	}
	return "", fmt.Errorf("no checksum entry for %s", assetName)
}

// verifyChecksum verifies filePath's SHA-256 against expectedHash.
func verifyChecksum(filePath, expectedHash string) (resultErr error) {
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer func() {
		if err := f.Close(); err != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("updater: close checksum file: %w", err))
		}
	}()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}

	actualHash := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(actualHash, expectedHash) {
		return fmt.Errorf("updater: checksum mismatch: expected %s, got %s", expectedHash, actualHash)
	}
	return nil
}
