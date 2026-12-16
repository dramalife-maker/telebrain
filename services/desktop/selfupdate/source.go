package selfupdate

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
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
	// PublicKey is the key whose signature the executable of a release must carry; nil accepts its checksum alone.
	PublicKey ed25519.PublicKey
	// Err, when set, refuses the source; it is how a source says that the key it was asked for cannot be read.
	Err error
}

// releases is the GitHub provider of the updater that counts only a stable release with a verifiable executable, and
// tells how far a download is.
type releases struct {
	*github.Provider
	progress func(written, total int64)
	// failed is told that a download did not receive the whole file.
	failed func()
	// key is the key of the signature a release must carry, nil for none.
	key    ed25519.PublicKey
	client *http.Client

	// mutex guards signatureURL.
	mutex sync.Mutex
	// signatureURL is the API URL of the signature sidecar of the executable the last check picked, blank for none.
	signatureURL string
}

func newReleases(source Source, progress func(written, total int64), failed func()) (*releases, error) {
	if source.Err != nil {
		return nil, source.Err
	}
	if source.Repository == "" {
		source.Repository = Repository
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = responseTimeout
	client := &http.Client{Transport: stableOnly{next: transport}}
	found := &releases{progress: progress, failed: failed, key: source.PublicKey, client: client}
	provider, err := github.New(github.Config{
		Repository: source.Repository, BaseURL: source.BaseURL, ChecksumAsset: checksumsAsset, AssetMatcher: found.matchExecutable,
		HTTPClient: client,
	})
	if err != nil {
		return nil, fmt.Errorf("set up the releases of %s: %w", source.Repository, err)
	}
	found.Provider = provider
	return found, nil
}

// matchExecutable picks the executable of a release that has exactly one, and keeps the URL of its signature sidecar.
func (provider *releases) matchExecutable(_ updater.CheckRequest, assets []github.ReleaseAsset) int {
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
	signatureURL := ""
	for _, asset := range assets {
		if found >= 0 && asset.Name == assets[found].Name+SignatureSuffix {
			signatureURL = asset.URL
		}
	}
	provider.mutex.Lock()
	provider.signatureURL = signatureURL
	provider.mutex.Unlock()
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
	if err := provider.checkSignature(ctx, found); err != nil {
		return nil, err
	}
	return found, nil
}

// checkSignature refuses a release whose executable has no signature of the release key over its line of
// checksums.txt; without a key every release passes. The updater then checks the download against that checksum.
func (provider *releases) checkSignature(ctx context.Context, found *updater.Release) error {
	if provider.key == nil {
		return nil
	}
	provider.mutex.Lock()
	url := provider.signatureURL
	provider.mutex.Unlock()
	if url == "" {
		return errUnsigned
	}
	content, err := fetchSignature(ctx, provider.client, url)
	if err != nil {
		return err
	}
	return verifySignature(provider.key, found.Artifact.Filename, found.Verification.Digest, content)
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
