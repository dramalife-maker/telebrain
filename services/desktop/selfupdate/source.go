package selfupdate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

const (
	// Repository is the GitHub repository the releases of telebrain are published in.
	Repository = "dramalife-maker/telebrain"
	// checksumsAsset is the sidecar of a release with the SHA256 of its assets.
	checksumsAsset = "checksums.txt"
	// responseTimeout bounds the wait for the headers of a response; a download has no overall limit.
	responseTimeout = 30 * time.Second
	// releaseBodyLimit bounds the description of a release that is read.
	releaseBodyLimit = 4 << 20
)

// executableName is the name of the executable of a release of the tray build.
var executableName = regexp.MustCompile(`^telebrain-desktop-v[0-9]+\.[0-9]+\.[0-9]+-windows-amd64\.exe$`)

// errUnverifiable is a release without the executable of its version or without its checksum.
var errUnverifiable = errors.New("the release has no executable of its version with a checksum")

// Source says where the releases are; the zero value is the GitHub repository of telebrain.
type Source struct {
	// Repository is "owner/name".
	Repository string
	// BaseURL replaces https://api.github.com.
	BaseURL string
}

// releases is the GitHub provider of the updater that counts only a stable release with a verifiable executable, and
// tells how far a download is.
type releases struct {
	*github.Provider
	progress func(written, total int64)
	// failed is told that a download did not receive the whole file.
	failed func()
}

func newReleases(source Source, progress func(written, total int64), failed func()) (*releases, error) {
	if source.Repository == "" {
		source.Repository = Repository
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = responseTimeout
	provider, err := github.New(github.Config{
		Repository: source.Repository, BaseURL: source.BaseURL, ChecksumAsset: checksumsAsset, AssetMatcher: matchExecutable,
		HTTPClient: &http.Client{Transport: stableOnly{next: transport}},
	})
	if err != nil {
		return nil, fmt.Errorf("set up the releases of %s: %w", source.Repository, err)
	}
	return &releases{Provider: provider, progress: progress, failed: failed}, nil
}

// matchExecutable picks the executable of a release that has exactly one.
func matchExecutable(_ updater.CheckRequest, assets []github.ReleaseAsset) int {
	found := -1
	for index, asset := range assets {
		if !executableName.MatchString(asset.Name) {
			continue
		}
		if found >= 0 {
			return -1
		}
		found = index
	}
	return found
}

// Check implements updater.Provider.
func (provider *releases) Check(ctx context.Context, request updater.CheckRequest) (*updater.Release, error) {
	found, err := provider.Provider.Check(ctx, request)
	if err != nil {
		// the provider says so when the matcher finds no executable
		if strings.Contains(err.Error(), "has no asset") {
			return nil, errors.Join(errUnverifiable, err)
		}
		return nil, err
	}
	if found == nil {
		return nil, nil
	}
	// the updater installs a release without a checksum unverified
	if found.Verification == nil || len(found.Verification.Digest) == 0 || found.Artifact.Filename != "telebrain-desktop-v"+found.Version+"-windows-amd64.exe" {
		return nil, errUnverifiable
	}
	return found, nil
}

// Download implements updater.Provider.
func (provider *releases) Download(ctx context.Context, release *updater.Release, destination io.Writer, report func(written, total int64)) error {
	err := provider.Provider.Download(ctx, release, destination, func(written, total int64) {
		report(written, total)
		provider.progress(written, total)
	})
	if err != nil {
		provider.failed()
	}
	return err
}

// stableOnly answers 404 for a latest release that is a draft or a prerelease.
type stableOnly struct{ next http.RoundTripper }

// RoundTrip implements http.RoundTripper.
func (transport stableOnly) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := transport.next.RoundTrip(request)
	if err != nil || response.StatusCode != http.StatusOK || !strings.HasSuffix(request.URL.Path, "/releases/latest") {
		return response, err
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, releaseBodyLimit))
	_ = response.Body.Close()
	if err != nil {
		return nil, fmt.Errorf("read the latest release: %w", err)
	}
	var latest struct {
		Draft      bool `json:"draft"`
		Prerelease bool `json:"prerelease"`
	}
	if json.Unmarshal(body, &latest) == nil && (latest.Draft || latest.Prerelease) {
		response.StatusCode, response.Status, body = http.StatusNotFound, "404 Not Found", nil
	}
	response.Body, response.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
	return response, nil
}
