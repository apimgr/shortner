package updater

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// ago returns a UTC timestamp days in the past, for defer-window tests.
func ago(days int) time.Time {
	return time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour)
}

func TestValidBranch(t *testing.T) {
	for _, name := range Branches {
		if !ValidBranch(name) {
			t.Errorf("ValidBranch(%q) = false, want true", name)
		}
	}
	for _, name := range []string{"", "nightly", "Stable", "release"} {
		if ValidBranch(name) {
			t.Errorf("ValidBranch(%q) = true, want false", name)
		}
	}
}

func TestWindowsCleanupWarningUsesResolvedLanguage(t *testing.T) {
	warning := windowsCleanupWarningText("shortner", "shortner.old", "access denied", "es")
	if !strings.Contains(warning, "advertencia:") || !strings.Contains(warning, "shortner.old") {
		t.Fatalf("windowsCleanupWarningText() = %q, want localized warning and file path", warning)
	}
}

func TestNormalizeBranchAliases(t *testing.T) {
	for _, alias := range []string{"daily", "rolling", "dev", "development"} {
		if got := NormalizeBranch(alias); got != BranchDevel {
			t.Errorf("NormalizeBranch(%q) = %q, want %q", alias, got, BranchDevel)
		}
	}
}

func TestCreateUpdateTempDirIsProjectScoped(t *testing.T) {
	tempRoot := t.TempDir()
	t.Setenv("TMPDIR", tempRoot)

	dir, err := createUpdateTempDir()
	if err != nil {
		t.Fatalf("createUpdateTempDir() error = %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	wantPrefix := filepath.Join(tempRoot, repoOwner, repoName+"-")
	if !strings.HasPrefix(dir, wantPrefix) {
		t.Errorf("temp dir = %q, want prefix %q", dir, wantPrefix)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat temp dir: %v", err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Errorf("temp dir permissions = %o, want 700", info.Mode().Perm())
	}
}

func TestReleaseVersionAndKey(t *testing.T) {
	published := time.Date(2026, 8, 19, 6, 0, 0, 0, time.UTC)
	stable := Release{TagName: "v1.2.3", PublishedAt: published}
	if got := stable.Version(); got != "v1.2.3" {
		t.Errorf("Version() = %q, want v1.2.3", got)
	}
	if got := stable.Key(); got != "v1.2.3" {
		t.Errorf("Key() = %q, want v1.2.3", got)
	}

	// The rolling devel tag never changes, so both the label and the
	// notification key must be derived from the publish time instead.
	devel := Release{TagName: DevelTag, Prerelease: true, PublishedAt: published}
	if got := devel.Version(); !strings.Contains(got, "2026-08-19T06:00:00Z") {
		t.Errorf("Version() = %q, want the publish time", got)
	}
	if got := devel.Key(); got != "devel@2026-08-19T06:00:00Z" {
		t.Errorf("Key() = %q, want the publish-time key", got)
	}
	second := Release{TagName: DevelTag, Prerelease: true, PublishedAt: published.Add(24 * time.Hour)}
	if devel.Key() == second.Key() {
		t.Error("two nightly rebuilds share a notification key; the notice would fire only once")
	}
}

func TestMatchesBranch(t *testing.T) {
	stable := Release{TagName: "v1.0.0"}
	beta := Release{TagName: "202512051430-beta", Prerelease: true}
	devel := Release{TagName: DevelTag, Prerelease: true}
	other := Release{TagName: "v2.0.0-rc1", Prerelease: true}

	tests := []struct {
		name    string
		release Release
		branch  string
		want    bool
	}{
		// Channels are cumulative: stable releases match everywhere.
		{"stable/stable", stable, BranchStable, true},
		{"stable/beta", stable, BranchBeta, true},
		{"stable/devel", stable, BranchDevel, true},
		{"beta/stable", beta, BranchStable, false},
		{"beta/beta", beta, BranchBeta, true},
		{"beta/devel", beta, BranchDevel, true},
		{"devel/stable", devel, BranchStable, false},
		{"devel/beta", devel, BranchBeta, false},
		{"devel/devel", devel, BranchDevel, true},
		{"rc/devel", other, BranchDevel, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := matchesBranch(tt.release, tt.branch); got != tt.want {
				t.Errorf("matchesBranch(%q, %q) = %v, want %v", tt.release.TagName, tt.branch, got, tt.want)
			}
		})
	}
}

func TestEligible(t *testing.T) {
	tests := []struct {
		name      string
		release   Release
		deferDays int
		want      bool
	}{
		{"no window", Release{PublishedAt: ago(0)}, 0, true},
		{"negative window", Release{PublishedAt: ago(0)}, -5, true},
		{"no publish date", Release{}, 30, true},
		{"aged past window", Release{PublishedAt: ago(40)}, 30, true},
		{"exactly at window", Release{PublishedAt: ago(30)}, 30, true},
		{"inside window", Release{PublishedAt: ago(5)}, 30, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Eligible(tt.release, tt.deferDays, time.Now().UTC()); got != tt.want {
				t.Errorf("Eligible = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSelect(t *testing.T) {
	now := time.Now().UTC()
	// GitHub returns releases newest-first; these mirror the AI.md PART 22
	// "Defer Semantics" worked example.
	releases := []Release{
		{TagName: "v1.2.4", PublishedAt: ago(5)},
		{TagName: "202608100000-beta", Prerelease: true, PublishedAt: ago(10)},
		{TagName: "v1.2.3", PublishedAt: ago(40)},
		{TagName: "v1.2.2", PublishedAt: ago(90)},
	}

	tests := []struct {
		name      string
		current   string
		branch    string
		deferDays int
		want      string
	}{
		{"newest stable", "v1.2.2", BranchStable, 0, "v1.2.4"},
		{"defer window picks the aged release", "v1.2.2", BranchStable, 30, "v1.2.3"},
		{"beta sees betas and stables", "v1.2.2", BranchBeta, 0, "v1.2.4"},
		{"already current", "v1.2.4", BranchStable, 0, ""},
		{"current is newest stable, beta channel", "v1.2.4", BranchBeta, 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Select(releases, tt.current, tt.branch, 0, tt.deferDays, now)
			if tt.want == "" {
				if got != nil {
					t.Fatalf("Select = %q, want nil", got.TagName)
				}
				return
			}
			if got == nil {
				t.Fatalf("Select = nil, want %q", tt.want)
			}
			if got.TagName != tt.want {
				t.Errorf("Select = %q, want %q", got.TagName, tt.want)
			}
		})
	}
}

func TestSelectNeverDowngrades(t *testing.T) {
	// The running build is the newest release. Walking past it would pick
	// the next entry down, silently installing an older binary.
	releases := []Release{
		{TagName: "v2.0.0", PublishedAt: ago(1)},
		{TagName: "v1.9.0", PublishedAt: ago(60)},
	}
	if got := Select(releases, "v2.0.0", BranchStable, 0, 0, time.Now().UTC()); got != nil {
		t.Errorf("Select = %q, want nil (a downgrade was selected)", got.TagName)
	}
}

func TestSelectDevelUsesBuildEpoch(t *testing.T) {
	published := time.Now().UTC().Add(-2 * time.Hour)
	releases := []Release{{TagName: DevelTag, Prerelease: true, PublishedAt: published}}

	// Built before tonight's nightly: an update exists.
	older := published.Add(-24 * time.Hour).Unix()
	if got := Select(releases, "devel", BranchDevel, older, 0, time.Now().UTC()); got == nil {
		t.Error("Select = nil, want the newer nightly")
	}
	// Built after it: nothing to do, even though the tag is unchanged.
	newer := published.Add(time.Hour).Unix()
	if got := Select(releases, "devel", BranchDevel, newer, 0, time.Now().UTC()); got != nil {
		t.Errorf("Select = %q, want nil (candidate is not more than one hour newer)", got.Version())
	}
	if got := Select(releases, "devel", BranchDevel, published.Add(-61*time.Minute).Unix(), 0, time.Now().UTC()); got == nil {
		t.Error("Select = nil, want candidate more than one hour newer")
	}
}

func TestBinaryName(t *testing.T) {
	want := "shortner-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		want += ".exe"
	}
	if got := BinaryName(); got != want {
		t.Errorf("BinaryName() = %q, want %q", got, want)
	}
}

// withAPI points the package at srv for the duration of the test.
func withAPI(t *testing.T, srv *httptest.Server) {
	t.Helper()
	prev := apiBaseURL
	apiBaseURL = srv.URL
	t.Cleanup(func() { apiBaseURL = prev })
}

func TestCheckForUpdateNotFoundMeansCurrent(t *testing.T) {
	// AI.md PART 22: "HTTP 404 from GitHub API means no updates available".
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	}))
	defer srv.Close()
	withAPI(t, srv)

	release, err := CheckForUpdate(context.Background(), "v1.0.0", BranchStable, 0)
	if err != nil {
		t.Fatalf("CheckForUpdate error = %v, want nil", err)
	}
	if release != nil {
		t.Errorf("CheckForUpdate = %q, want nil", release.TagName)
	}
}

func TestCheckForUpdateStableUsesLatestEndpoint(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if _, err := fmt.Fprint(w, `{"tag_name":"v1.5.0","prerelease":false,"published_at":"2026-01-01T00:00:00Z"}`); err != nil {
			t.Errorf("writing release response: %v", err)
		}
	}))
	defer srv.Close()
	withAPI(t, srv)

	release, err := CheckForUpdate(context.Background(), "v1.0.0", BranchStable, 0)
	if err != nil {
		t.Fatalf("CheckForUpdate error = %v", err)
	}
	if gotPath != "/repos/apimgr/shortner/releases/latest" {
		t.Errorf("path = %q, want the latest-release endpoint", gotPath)
	}
	if release == nil || release.TagName != "v1.5.0" {
		t.Fatalf("CheckForUpdate = %+v, want v1.5.0", release)
	}
}

func TestCheckEligibleUsesFullList(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if _, err := fmt.Fprintf(w, `[{"tag_name":"v1.2.4","published_at":%q},{"tag_name":"v1.2.3","published_at":%q}]`,
			ago(5).Format(time.RFC3339), ago(40).Format(time.RFC3339)); err != nil {
			t.Errorf("writing releases response: %v", err)
		}
	}))
	defer srv.Close()
	withAPI(t, srv)

	release, err := CheckEligible(context.Background(), "v1.2.2", BranchStable, 0, 30, time.Now().UTC())
	if err != nil {
		t.Fatalf("CheckEligible error = %v", err)
	}
	if gotPath != "/repos/apimgr/shortner/releases" {
		t.Errorf("path = %q, want the full releases list (the newest may be deferred)", gotPath)
	}
	if release == nil || release.TagName != "v1.2.3" {
		t.Fatalf("CheckEligible = %+v, want the aged v1.2.3", release)
	}
}

func TestCheckForUpdateAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()
	withAPI(t, srv)

	if _, err := CheckForUpdate(context.Background(), "v1.0.0", BranchStable, 0); err == nil {
		t.Fatal("CheckForUpdate error = nil, want an API error")
	}
}

func TestVerifyChecksum(t *testing.T) {
	path := filepath.Join(t.TempDir(), "binary")
	payload := []byte("shortner release binary")
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}
	sum := sha256.Sum256(payload)
	hash := hex.EncodeToString(sum[:])

	if err := verifyChecksum(path, hash); err != nil {
		t.Errorf("verifyChecksum error = %v, want nil", err)
	}
	// Hex case must not matter.
	if err := verifyChecksum(path, strings.ToUpper(hash)); err != nil {
		t.Errorf("verifyChecksum (uppercase) error = %v, want nil", err)
	}
	if err := verifyChecksum(path, strings.Repeat("0", 64)); err == nil {
		t.Error("verifyChecksum error = nil, want a mismatch error")
	}
	if err := verifyChecksum(filepath.Join(t.TempDir(), "missing"), hash); err == nil {
		t.Error("verifyChecksum error = nil for a missing file, want an error")
	}
}

func TestFetchExpectedChecksum(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := fmt.Fprint(w, "aaaa  shortner-linux-amd64\nbbbb  shortner-darwin-arm64\n"); err != nil {
			t.Errorf("writing checksum response: %v", err)
		}
	}))
	defer srv.Close()

	release := &Release{Assets: []Asset{{Name: "sha256.txt", BrowserDownloadURL: srv.URL + "/sha256.txt"}}}
	got, err := fetchExpectedChecksum(context.Background(), release, "shortner-darwin-arm64")
	if err != nil {
		t.Fatalf("fetchExpectedChecksum error = %v", err)
	}
	if got != "bbbb" {
		t.Errorf("checksum = %q, want bbbb", got)
	}

	if _, err := fetchExpectedChecksum(context.Background(), release, "shortner-plan9-386"); err == nil {
		t.Error("error = nil for an unlisted asset, want an error")
	}
	if _, err := fetchExpectedChecksum(context.Background(), &Release{}, "shortner-linux-amd64"); err == nil {
		t.Error("error = nil for a release with no sha256.txt, want an error")
	}
}

func TestDoUpdateWithoutPlatformAsset(t *testing.T) {
	// A release carrying no binary for this platform must fail before it
	// touches the running executable.
	err := DoUpdate(context.Background(), &Release{TagName: "v1.0.0"})
	if !errors.Is(err, ErrNoAsset) {
		t.Errorf("DoUpdate error = %v, want ErrNoAsset", err)
	}
}

func TestStageAndApplyUpdateVerifiesOfficialRelease(t *testing.T) {
	payload := []byte("verified staged release")
	sum := sha256.Sum256(payload)
	digest := hex.EncodeToString(sum[:])
	assetName := BinaryName()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/binary":
			_, _ = w.Write(payload)
		case "/sha256.txt":
			_, _ = fmt.Fprintf(w, "%s  %s\n", digest, assetName)
		case "/repos/apimgr/shortner/releases/tags/v2.0.0", "/repos/apimgr/shortner/releases/latest":
			_, _ = fmt.Fprintf(w, `{"tag_name":"v2.0.0","assets":[{"name":%q,"browser_download_url":%q,"size":%d},{"name":"sha256.txt","browser_download_url":%q}]}`,
				assetName, srvURL(r), len(payload), srvURLPath(r, "/sha256.txt"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	withAPI(t, srv)
	// Replace the release's binary URL with this server's binary endpoint.
	release := &Release{TagName: "v2.0.0", Assets: []Asset{
		{Name: assetName, BrowserDownloadURL: srv.URL + "/binary", Size: int64(len(payload))},
		{Name: "sha256.txt", BrowserDownloadURL: srv.URL + "/sha256.txt"},
	}}
	dataDir := t.TempDir()
	if err := StageUpdate(context.Background(), release, dataDir); err != nil {
		t.Fatalf("StageUpdate() error = %v", err)
	}
	stagedPath := filepath.Join(dataDir, "update", "shortner.new")
	got, err := os.ReadFile(stagedPath)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("staged payload = %q, error = %v", got, err)
	}
	prevReplace, prevRestart := replaceStagedBinary, restartStagedBinary
	replaceStagedBinary = func(current, staged, _ string) error {
		if current == "" || staged == stagedPath {
			t.Errorf("replace paths = %q, %q", current, staged)
		}
		verified, err := os.ReadFile(staged)
		if err != nil || string(verified) != string(payload) {
			t.Errorf("verified replacement payload = %q, error = %v", verified, err)
		}
		return nil
	}
	restartStagedBinary = func() error { return nil }
	t.Cleanup(func() { replaceStagedBinary, restartStagedBinary = prevReplace, prevRestart })
	if err := ApplyStaged(context.Background(), dataDir, "v1.0.0", BranchStable, 0); err != nil {
		t.Fatalf("ApplyStaged() error = %v", err)
	}
	if _, err := os.Stat(stagedPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("staged binary remains after apply: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "update", "rollback", rollbackMetadataName)); err != nil {
		t.Errorf("rollback snapshot is missing after apply: %v", err)
	}
	state := LoadState(StatePath(dataDir))
	if state.PendingInstalledVersion != "v2.0.0" || state.PendingPreviousVersion != "v1.0.0" {
		t.Errorf("pending installed event state = %+v", state)
	}
}

func TestApplyStagedSurfacesReplaceAndRestartFailures(t *testing.T) {
	payload := []byte("verified staged release")
	sum := sha256.Sum256(payload)
	digest := hex.EncodeToString(sum[:])
	assetName := BinaryName()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/binary":
			_, _ = w.Write(payload)
		case "/sha256.txt":
			_, _ = fmt.Fprintf(w, "%s  %s\n", digest, assetName)
		case "/repos/apimgr/shortner/releases/tags/v2.0.0", "/repos/apimgr/shortner/releases/latest":
			_, _ = fmt.Fprintf(w, `{"tag_name":"v2.0.0","assets":[{"name":%q,"browser_download_url":%q,"size":%d},{"name":"sha256.txt","browser_download_url":%q}]}`,
				assetName, srvURL(r), len(payload), srvURLPath(r, "/sha256.txt"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	withAPI(t, srv)

	tests := []struct {
		name          string
		replaceErr    error
		restartErr    error
		wantRestarted bool
	}{
		{name: "replacement failure", replaceErr: errors.New("replace failed")},
		{name: "restart failure", restartErr: errors.New("restart failed"), wantRestarted: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dataDir := t.TempDir()
			updateDir := filepath.Join(dataDir, "update")
			if err := os.MkdirAll(updateDir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(updateDir, "shortner.new"), payload, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(updateDir, "release.json"), []byte(`{"tag_name":"v2.0.0"}`), 0o600); err != nil {
				t.Fatal(err)
			}

			prevReplace, prevRestart := replaceStagedBinary, restartStagedBinary
			restarted := false
			replaceStagedBinary = func(current, staged, _ string) error {
				if current == "" {
					t.Error("replacement received an empty current binary path")
				}
				verified, err := os.ReadFile(staged)
				if err != nil || string(verified) != string(payload) {
					t.Errorf("verified replacement payload = %q, error = %v", verified, err)
				}
				return tt.replaceErr
			}
			restartStagedBinary = func() error {
				restarted = true
				return tt.restartErr
			}
			t.Cleanup(func() { replaceStagedBinary, restartStagedBinary = prevReplace, prevRestart })

			err := ApplyStaged(context.Background(), dataDir, "v1.0.0", BranchStable, 0)
			wantErr := tt.replaceErr
			if wantErr == nil {
				wantErr = tt.restartErr
			}
			if !errors.Is(err, wantErr) {
				t.Fatalf("ApplyStaged() error = %v, want %v", err, wantErr)
			}
			if restarted != tt.wantRestarted {
				t.Errorf("restart called = %t, want %t", restarted, tt.wantRestarted)
			}
			if _, err := os.Stat(filepath.Join(updateDir, "shortner.new")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("staged binary remains after failure: %v", err)
			}
			if tt.restartErr != nil {
				if _, err := os.Stat(filepath.Join(updateDir, "rollback", rollbackMetadataName)); err != nil {
					t.Errorf("rollback snapshot is missing after restart failure: %v", err)
				}
			} else if _, err := os.Stat(updateDir); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("staging directory remains after replacement failure: %v", err)
			}
			state := LoadState(StatePath(dataDir))
			if state.PendingInstalledVersion != "" || state.PendingPreviousVersion != "" {
				t.Errorf("failure left pending installed update state: %+v", state)
			}
		})
	}
}

func TestVerifiedStagedCopyRejectsSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not enable scheduled staged installation")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte("official bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "staged")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("official bytes"))
	if _, err := verifiedStagedCopy(link, dir, hex.EncodeToString(sum[:]), int64(len("official bytes"))); err == nil {
		t.Fatal("verifiedStagedCopy followed a staged symlink")
	}
}

func TestReadStagedMetadataRejectsOversizedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "release.json")
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), maxStagedMetadataSize+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readStagedMetadata(path); err == nil {
		t.Fatal("readStagedMetadata() accepted a file above its size limit")
	}
}

func TestBinaryAssetRejectsInvalidOfficialSize(t *testing.T) {
	for _, size := range []int64{0, maxUpdateBinarySize + 1} {
		release := &Release{Assets: []Asset{{
			Name: BinaryName(), BrowserDownloadURL: "https://example.com/binary", Size: size,
		}}}
		if _, _, err := binaryAsset(release, BinaryName()); err == nil {
			t.Errorf("binaryAsset(size=%d) error = nil, want invalid-size error", size)
		}
	}
}

func TestVerifiedStagedCopyRejectsSizeMismatch(t *testing.T) {
	dir := t.TempDir()
	stagedPath := filepath.Join(dir, "shortner.new")
	payload := []byte("official bytes")
	if err := os.WriteFile(stagedPath, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	if _, err := verifiedStagedCopy(stagedPath, dir, hex.EncodeToString(sum[:]), int64(len(payload)+1)); err == nil {
		t.Fatal("verifiedStagedCopy() accepted a staged binary with the wrong size")
	}
	if _, err := verifiedStagedCopy(stagedPath, dir, hex.EncodeToString(sum[:]), maxUpdateBinarySize+1); err == nil {
		t.Fatal("verifiedStagedCopy() accepted a release size above the hard limit")
	}
}

func TestSnapshotRollbackStoresVerifiedBinaryMetadata(t *testing.T) {
	root := t.TempDir()
	binary := filepath.Join(root, "shortner")
	content := []byte("previous executable bytes")
	if err := os.WriteFile(binary, content, 0o751); err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(root, "data")
	if err := SnapshotRollback(binary, dataDir, "1.2.3"); err != nil {
		t.Fatalf("SnapshotRollback() error = %v", err)
	}
	rollbackDir := filepath.Join(dataDir, "update", "rollback")
	metadata, err := readRollbackMetadata(filepath.Join(rollbackDir, rollbackMetadataName))
	if err != nil {
		t.Fatal(err)
	}
	if metadata.Version != "1.2.3" || metadata.GOOS != runtime.GOOS || metadata.GOARCH != runtime.GOARCH {
		t.Fatalf("rollback metadata = %+v", metadata)
	}
	if err := verifyRollbackBinary(filepath.Join(rollbackDir, repoName), metadata); err != nil {
		t.Fatalf("verifyRollbackBinary() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(rollbackDir, repoName), []byte("tampered"), 0o751); err != nil {
		t.Fatal(err)
	}
	if err := verifyRollbackBinary(filepath.Join(rollbackDir, repoName), metadata); err == nil {
		t.Fatal("verifyRollbackBinary() accepted a modified rollback binary")
	}
}

func srvURL(r *http.Request) string { return "http://" + r.Host + "/binary" }

func srvURLPath(r *http.Request, path string) string { return "http://" + r.Host + path }
