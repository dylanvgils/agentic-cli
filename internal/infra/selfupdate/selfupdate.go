// Package selfupdate downloads and installs new releases of the agentic binary from GitHub.
package selfupdate

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/infra/cleanup"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/infra/version"
)

const (
	checkInterval = 24 * time.Hour
	// repo is agentic's GitHub repository.
	repo            = "dylanvgils/agentic-cli"
	releasesBaseURL = "https://github.com/" + repo + "/releases/download"

	checksumFile = "checksums.txt"
)

var (
	ErrChecksumMismatch = errors.New("checksum mismatch: downloaded archive may be corrupt")
	ErrBinaryNotFound   = errors.New("binary not found in release archive")
)

// Releases fetches and installs agentic's GitHub releases through Transport.
type Releases struct {
	Transport http.RoundTripper
}

// updater downloads, verifies and installs releases; progress goes through the logging package defaults.
type updater struct {
	client *http.Client
	cosign string // cosign binary, or "" to skip the signature check

	cosignTimeout time.Duration
}

// releaseFiles locates one release's archive for this platform and its checksums.
type releaseFiles struct {
	archiveName  string
	archiveURL   string
	checksumsURL string
	ext          string
	version      string
}

// ShouldCheck reports whether enough time has passed since lastCheck to run another update check; nil (never checked) always returns true.
func ShouldCheck(lastCheck *time.Time) bool {
	if lastCheck == nil {
		return true
	}
	return time.Since(*lastCheck) >= checkInterval
}

// IsNewer reports if latest is newer; never for a pre-release, always for a dev build.
func IsNewer(current, latest string) bool {
	if current == "" || latest == "" {
		return false
	}

	if strings.Contains(current, "-") {
		return false
	}

	upToDate, err := version.AtLeast(current, latest)
	return err != nil || !upToDate
}

// Update downloads the given release version and replaces the running binary, verifying its signature when cosign is
// installed. Progress goes to stderr.
func (r Releases) Update(version string) error {
	execPath, err := executablePath()
	if err != nil {
		return err
	}

	u := updater{
		client: r.client(),
		cosign: cosignPath(),

		cosignTimeout: cosignTimeout,
	}
	files := newReleaseFiles(releasesBaseURL, version)
	return u.update(files, execPath)
}

// client sends through Transport.
func (r Releases) client() *http.Client {
	return &http.Client{Transport: r.Transport}
}

// update installs rel over targetPath.
func (u updater) update(rel releaseFiles, targetPath string) (err error) {
	tmpDir, err := os.MkdirTemp("", "agentic-update-*")
	if err != nil {
		return fmt.Errorf("create temp dir: %w", err)
	}
	defer cleanup.Capture(&err, func() error { return os.RemoveAll(tmpDir) })

	// Extract next to the target so the rename stays on one filesystem; a crash leaves the old binary intact.
	stagingPath := targetPath + ".new"
	if err := u.download(rel, tmpDir, stagingPath); err != nil {
		_ = os.Remove(stagingPath)
		return err
	}

	return installBinary(stagingPath, targetPath)
}

// download downloads and verifies rel into tmpDir and extracts its binary to binaryPath.
func (u updater) download(rel releaseFiles, tmpDir, binaryPath string) error {
	archivePath := filepath.Join(tmpDir, rel.archiveName)
	checksumsPath := filepath.Join(tmpDir, checksumFile)

	if err := downloadFile(u.client, rel.archiveURL, archivePath); err != nil {
		return fmt.Errorf("download archive: %w", err)
	}

	if err := downloadFile(u.client, rel.checksumsURL, checksumsPath); err != nil {
		return fmt.Errorf("download checksums: %w", err)
	}

	if err := u.checkSignature(rel, checksumsPath); err != nil {
		return err
	}

	logging.Detail("verifying checksum...")
	if err := verifyChecksum(archivePath, rel.archiveName, checksumsPath); err != nil {
		return err
	}

	if err := extractBinary(archivePath, rel.ext, binaryPath); err != nil {
		return fmt.Errorf("extract binary: %w", err)
	}

	return nil
}

// newReleaseFiles returns the location of version's archive for this platform under baseURL.
func newReleaseFiles(baseURL, version string) releaseFiles {
	semver := strings.TrimPrefix(version, "v")
	ext := archiveExt()
	archiveName := fmt.Sprintf("%s-%s-%s-%s%s", binaryName, semver, runtime.GOOS, runtime.GOARCH, ext)

	return releaseFiles{
		archiveName:  archiveName,
		archiveURL:   fmt.Sprintf("%s/%s/%s", baseURL, version, archiveName),
		checksumsURL: fmt.Sprintf("%s/%s/%s", baseURL, version, checksumFile),
		ext:          ext,
		version:      version,
	}
}

// executablePath returns the running binary's path with symlinks resolved.
func executablePath() (string, error) {
	execPath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolve executable path: %w", err)
	}

	execPath, err = filepath.EvalSymlinks(execPath)
	if err != nil {
		return "", fmt.Errorf("resolve executable symlinks: %w", err)
	}

	return execPath, nil
}

// installBinary moves the staged binary over targetPath, keeping its mode.
func installBinary(stagingPath, targetPath string) error {
	mode := fs.FileMode(0o755)
	if info, err := os.Stat(targetPath); err == nil {
		mode = info.Mode()
	}

	if err := os.Chmod(stagingPath, mode); err != nil {
		_ = os.Remove(stagingPath)
		return fmt.Errorf("set permissions on new binary: %w", err)
	}

	if err := replaceBinary(stagingPath, targetPath); err != nil {
		_ = os.Remove(stagingPath)
		return fmt.Errorf("replace binary: %w", err)
	}

	return nil
}

// replaceBinary renames stagingPath to targetPath, which may be the running binary.
func replaceBinary(stagingPath, targetPath string) error {
	if runtime.GOOS == "windows" {
		return swapBinary(stagingPath, targetPath)
	}

	return os.Rename(stagingPath, targetPath)
}

// swapBinary first moves targetPath to .old, as Windows can't replace a running binary.
func swapBinary(stagingPath, targetPath string) error {
	// Left by the previous upgrade, as a running binary can't be deleted either
	oldPath := targetPath + ".old"
	if err := os.Remove(oldPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	if err := os.Rename(targetPath, oldPath); err != nil {
		return err
	}

	if err := os.Rename(stagingPath, targetPath); err != nil {
		restoreErr := os.Rename(oldPath, targetPath)
		return errors.Join(err, restoreErr)
	}

	return nil
}
