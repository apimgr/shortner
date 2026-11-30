package updater

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

const rollbackMetadataName = "metadata.json"

type rollbackMetadata struct {
	Version     string `json:"version"`
	GOOS        string `json:"goos"`
	GOARCH      string `json:"goarch"`
	Owner       string `json:"owner"`
	Group       string `json:"group"`
	PlatformACL string `json:"platform_acl,omitempty"`
	Mode        uint32 `json:"mode"`
	SHA256      string `json:"sha256"`
}

// SnapshotRollback atomically saves the installed executable and its
// platform and permission metadata before an update replaces it.
func SnapshotRollback(currentPath, dataDir, version string) (result error) {
	info, err := os.Stat(currentPath)
	if err != nil {
		return fmt.Errorf("updater: inspect installed binary for rollback: %w", err)
	}
	if !info.Mode().IsRegular() {
		return errors.New("updater: installed binary for rollback is not a regular file")
	}
	meta, err := rollbackFileMetadata(currentPath, info)
	if err != nil {
		return err
	}
	meta.Version, meta.GOOS, meta.GOARCH, meta.Mode = version, runtime.GOOS, runtime.GOARCH, uint32(info.Mode().Perm())
	rollbackDir := filepath.Join(dataDir, "update", "rollback")
	parent := filepath.Dir(rollbackDir)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return fmt.Errorf("updater: create rollback parent: %w", err)
	}
	if err := secureRollbackParent(parent); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, ".rollback-*")
	if err != nil {
		return fmt.Errorf("updater: create rollback staging directory: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(tmp); err != nil {
			result = errors.Join(result, fmt.Errorf("updater: remove rollback staging directory: %w", err))
		}
	}()
	if err := os.Chmod(tmp, 0o700); err != nil {
		return err
	}
	source, err := os.Open(currentPath)
	if err != nil {
		return err
	}
	dst, err := os.OpenFile(filepath.Join(tmp, repoName), os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		_ = source.Close()
		return err
	}
	h := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(dst, h), io.LimitReader(source, maxUpdateBinarySize+1))
	syncErr := dst.Sync()
	closeSrcErr, closeDstErr := source.Close(), dst.Close()
	if copyErr != nil || syncErr != nil || closeSrcErr != nil || closeDstErr != nil {
		return errors.Join(copyErr, syncErr, closeSrcErr, closeDstErr)
	}
	if written == 0 || written > maxUpdateBinarySize {
		return errors.New("updater: installed binary exceeds rollback size limit")
	}
	meta.SHA256 = hex.EncodeToString(h.Sum(nil))
	if err := restoreRollbackFileMetadata(filepath.Join(tmp, repoName), meta); err != nil {
		return err
	}
	encoded, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, rollbackMetadataName), append(encoded, '\n'), 0o600); err != nil {
		return err
	}
	return replaceRollbackDirectory(tmp, rollbackDir)
}

// Rollback validates the protected snapshot before restoring and restarting
// the current platform's executable.
func Rollback(dataDir string) (result error) {
	if err := ManualUpdatePermission(); err != nil {
		return err
	}
	currentPath, err := invokedExecutablePathForRollback()
	if err != nil {
		return err
	}
	dir := filepath.Join(dataDir, "update", "rollback")
	metadata, err := readRollbackMetadata(filepath.Join(dir, rollbackMetadataName))
	if err != nil {
		return err
	}
	if metadata.GOOS != runtime.GOOS || metadata.GOARCH != runtime.GOARCH || metadata.Version == "" {
		return errors.New("updater: rollback snapshot is incompatible with this platform")
	}
	binary := filepath.Join(dir, repoName)
	if err := verifyRollbackBinary(binary, metadata); err != nil {
		return err
	}
	staged, err := copyRollbackToInstall(binary, filepath.Dir(currentPath), os.FileMode(metadata.Mode))
	if err != nil {
		return err
	}
	defer func() {
		if err := os.Remove(staged); err != nil && !errors.Is(err, os.ErrNotExist) {
			result = errors.Join(result, fmt.Errorf("updater: remove staged rollback binary: %w", err))
		}
	}()
	if err := restoreRollbackFileMetadata(staged, metadata); err != nil {
		return err
	}
	if err := replaceRollbackBinary(currentPath, staged); err != nil {
		return err
	}
	return restartSelf()
}

func readRollbackMetadata(path string) (rollbackMetadata, error) {
	var metadata rollbackMetadata
	if err := validateRollbackDirectory(filepath.Dir(path)); err != nil {
		return metadata, err
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() > maxStagedMetadataSize {
		return metadata, errors.New("updater: rollback metadata is missing or unsafe")
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &metadata) != nil || metadata.Owner == "" || metadata.Group == "" || metadata.SHA256 == "" || metadata.Mode == 0 {
		return metadata, errors.New("updater: rollback metadata is invalid")
	}
	return metadata, nil
}

func verifyRollbackBinary(path string, metadata rollbackMetadata) error {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() <= 0 || info.Size() > maxUpdateBinarySize {
		return errors.New("updater: rollback binary is missing or unsafe")
	}
	if uint32(info.Mode().Perm()) != metadata.Mode {
		return errors.New("updater: rollback binary permissions do not match metadata")
	}
	if err := validateRollbackFileMetadata(path, metadata); err != nil {
		return err
	}
	return verifyChecksum(path, metadata.SHA256)
}

func copyRollbackToInstall(source, dir string, mode os.FileMode) (string, error) {
	in, err := os.Open(source)
	if err != nil {
		return "", err
	}
	out, err := os.CreateTemp(dir, ".rollback-restore-*")
	if err != nil {
		_ = in.Close()
		return "", err
	}
	path := out.Name()
	_, copyErr := io.Copy(out, io.LimitReader(in, maxUpdateBinarySize+1))
	closeInErr, closeOutErr := in.Close(), out.Close()
	if err := errors.Join(copyErr, closeInErr, closeOutErr); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	if err := os.Chmod(path, mode); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}
