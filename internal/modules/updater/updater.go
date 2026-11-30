// Package updater replaces this binary with a newer, verified release from GitHub.
package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"time"

	"github.com/AnindyaMajumder/Portly/internal/domain"
)

const (
	repository = "https://github.com/AnindyaMajumder/Portly"
	// A release archive is about 5 MiB
	maxArchive   = 64 << 20
	maxChecksums = 1 << 20
	// Slow links still finish, Ctrl-C ends it sooner
	requestTimeout = 10 * time.Minute
	maxRedirects   = 5
)

var latestTag = regexp.MustCompile(`/releases/tag/v([0-9]+\.[0-9]+\.[0-9]+)$`)

// Updater finds, verifies and installs releases.
type Updater struct {
	base   string
	client *http.Client
	// Like linux_amd64 or windows_arm64, empty if unknown
	platform func() string
	locate   func() (string, error)
}

// New returns an updater for the running binary. It reads nothing until used.
func New() *Updater {
	client := &http.Client{Timeout: requestTimeout, CheckRedirect: httpsOnly}
	return &Updater{base: repository, client: client, platform: buildPlatform, locate: runningBinary}
}

// runningBinary is the real file behind the running executable.
func runningBinary() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(executable)
}

// httpsOnly follows a few redirects, never to plain HTTP.
func httpsOnly(request *http.Request, via []*http.Request) error {
	if request.URL.Scheme != "https" || len(via) >= maxRedirects {
		return errors.New("unsafe redirect")
	}
	return nil
}

// buildPlatform names this binary's release archive, from what the Go toolchain recorded.
func buildPlatform() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	settings := map[string]string{}
	for _, setting := range info.Settings {
		settings[setting.Key] = setting.Value
	}
	system, arch := settings["GOOS"], settings["GOARCH"]
	if system == "" || arch == "" {
		return ""
	}
	if arch == "arm" {
		arch += "v" + strings.SplitN(settings["GOARM"], ",", 2)[0]
	}
	return system + "_" + arch
}

// Latest is the newest release's version, read from GitHub's redirect.
func (u *Updater) Latest(ctx context.Context) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodHead, u.base+"/releases/latest", nil)
	if err != nil {
		return "", fmt.Errorf("ask for the latest release: %w", err)
	}
	client := *u.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return "", failed(ctx, "Could not reach GitHub", err, "Check your connection and try again")
	}
	_ = response.Body.Close()
	location := response.Header.Get("Location")
	if match := latestTag.FindStringSubmatch(location); match != nil {
		return match[1], nil
	}
	if strings.HasSuffix(location, "/releases") {
		return "", domain.NewError(domain.CodeUpdateUnavailable,
			"Only pre-releases are published, and portly update works from 1.0.0",
			"Run the install command of the newer version from "+repository+"/releases")
	}
	return "", domain.NewError(domain.CodeUpdateUnavailable, "Could not find the latest release", "Try again later, or see "+repository+"/releases")
}

// InstallPath is the running binary's path, if Portly may replace it.
func (u *Updater) InstallPath() (string, error) {
	path, err := u.locate()
	if err != nil {
		return "", domain.NewError(domain.CodeUpdateUnavailable, "Could not find where portly is installed",
			"Download it from "+repository+"/releases/latest")
	}
	dir := filepath.Dir(path)
	if isPackaged(path) {
		return "", domain.NewError(domain.CodePackageManaged, "A package manager installed portly in "+dir,
			"Update it with that package manager, or install the new package from "+repository+"/releases/latest")
	}
	probe, err := os.CreateTemp(dir, ".portly-update-*")
	if err != nil {
		return "", cantWrite(dir, err)
	}
	_ = probe.Close()
	_ = os.Remove(probe.Name())
	return path, nil
}

// cantWrite tells a permission problem, which an administrator can solve, from the rest.
func cantWrite(dir string, err error) error {
	if errors.Is(err, fs.ErrPermission) {
		return domain.NewError(domain.CodePermissionDenied, "Can't write to "+dir, "Run the update as the owner of "+dir)
	}
	return domain.NewError(domain.CodeUpdateUnavailable, "Can't write to "+dir+": "+err.Error()+", nothing was changed",
		"Free some space or make the folder writable, then try again")
}

// Install downloads a release, verifies it and replaces the binary at path.
func (u *Updater) Install(ctx context.Context, version, path string) error {
	platform := u.platform()
	if !domain.IsReleaseVersion(version) || platform == "" {
		return domain.NewError(domain.CodeUpdateUnavailable, "No release matches this build", "Download it from "+repository+"/releases/latest")
	}
	// Release archives are named after the build's target, see archives in .goreleaser.yaml
	archive := "portly_" + version + "_" + platform + ".tar.gz"
	if strings.HasPrefix(platform, "windows_") {
		archive = strings.TrimSuffix(archive, ".tar.gz") + ".zip"
	}
	sums, err := u.download(ctx, version, "checksums.txt", maxChecksums)
	if err != nil {
		return err
	}
	want, found := checksumFor(sums, archive)
	if !found {
		return domain.NewError(domain.CodeUpdateUnavailable, "Release "+version+" has no build for "+platform, "See "+repository+"/releases for what is available")
	}
	data, err := u.download(ctx, version, archive, maxArchive)
	if err != nil {
		return err
	}
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != want {
		return domain.NewError(domain.CodeChecksumMismatch, "The download does not match its checksum, nothing was changed",
			"Try again. If it keeps failing, report it at "+repository+"/issues")
	}
	binary, err := extract(archive, data)
	if err != nil {
		return err
	}
	return replace(path, binary)
}

// download fetches one release file, refusing anything larger than limit.
func (u *Updater) download(ctx context.Context, version, name string, limit int64) ([]byte, error) {
	address := u.base + "/releases/download/v" + version + "/" + name
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", name, err)
	}
	response, err := u.client.Do(request)
	if err != nil {
		return nil, failed(ctx, "Could not download the update", err, "Check your connection and try again")
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode == http.StatusNotFound {
		return nil, domain.NewError(domain.CodeUpdateUnavailable, "Release "+version+" is not complete yet, "+name+" is missing",
			"Try again in a few minutes, or see "+repository+"/releases")
	}
	if response.StatusCode != http.StatusOK {
		return nil, failed(ctx, "Could not download the update", errors.New(response.Status), "Try again later")
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, failed(ctx, "Could not download the update", err, "Check your connection and try again")
	}
	if int64(len(data)) > limit {
		return nil, domain.NewError(domain.CodeUpdateUnavailable, name+" is larger than expected, nothing was changed", "Report it at "+repository+"/issues")
	}
	return data, nil
}

// failed explains a network failure without Go's request prefix, keeping Ctrl-C a cancellation.
func failed(ctx context.Context, message string, err error, hint string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var request *url.Error
	if errors.As(err, &request) {
		err = request.Err
	}
	return domain.NewError(domain.CodeUpdateUnavailable, message+": "+err.Error(), hint)
}

// checksumFor finds one file's SHA-256 in a checksums.txt.
func checksumFor(sums []byte, name string) (string, bool) {
	for line := range strings.Lines(string(sums)) {
		fields := strings.Fields(line)
		if len(fields) != 2 || fields[1] != name {
			continue
		}
		if sum, err := hex.DecodeString(fields[0]); err == nil && len(sum) == sha256.Size {
			return hex.EncodeToString(sum), true
		}
	}
	return "", false
}

// replace writes the new binary next to the old one, with its mode, then swaps them.
func replace(path string, binary []byte) error {
	dir := filepath.Dir(path)
	mode := fs.FileMode(0o755)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	temporary, err := os.CreateTemp(dir, ".portly-update-*")
	if err != nil {
		return cantWrite(dir, err)
	}
	// Gone already after a successful swap
	defer func() { _ = os.Remove(temporary.Name()) }()
	_, err = temporary.Write(binary)
	if err == nil {
		err = temporary.Chmod(mode)
	}
	if err == nil {
		err = temporary.Sync()
	}
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return cantWrite(dir, err)
	}
	return swapped(temporary.Name(), path)
}

// swapped explains a failed swap. Errors that already say what to do pass through.
func swapped(next, path string) error {
	err := swap(next, path)
	var known *domain.Error
	if err == nil || errors.As(err, &known) {
		return err
	}
	return domain.NewError(domain.CodeUpdateUnavailable, "Could not replace "+path+": "+err.Error()+", nothing was changed",
		"Close other portly windows and try again")
}
