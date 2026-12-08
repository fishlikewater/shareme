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
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fakeReleaseServer struct {
	server          *httptest.Server
	tag             string
	artifact        []byte
	sums            string
	omitSums        bool
	artifactStatus  int
	chunkDelay      time.Duration
	conditional304  atomic.Bool
	releaseRequests atomic.Int32
}

func (f *fakeReleaseServer) assetName() string {
	return "shareme-setup-" + strings.TrimPrefix(f.tag, "v") + ".exe"
}

func newFakeReleaseServer(t *testing.T, tag string, artifact []byte) *fakeReleaseServer {
	t.Helper()
	fake := &fakeReleaseServer{tag: tag, artifact: artifact}
	sum := sha256.Sum256(artifact)
	fake.sums = fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), fake.assetName())

	mux := http.NewServeMux()
	mux.HandleFunc(releaseLatestPath, func(w http.ResponseWriter, r *http.Request) {
		fake.releaseRequests.Add(1)
		if fake.conditional304.Load() && r.Header.Get("If-None-Match") != "" {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"etag-1"`)
		assets := []Asset{{
			Name:               fake.assetName(),
			BrowserDownloadURL: fake.server.URL + "/artifact",
			Size:               int64(len(fake.artifact)),
		}}
		if !fake.omitSums {
			assets = append(assets, Asset{
				Name:               checksumsAssetName,
				BrowserDownloadURL: fake.server.URL + "/sums",
				Size:               int64(len(fake.sums)),
			})
		}
		_ = json.NewEncoder(w).Encode(Release{
			TagName: fake.tag,
			Body:    "发布说明",
			HTMLURL: "https://example.test/release",
			Assets:  assets,
		})
	})
	mux.HandleFunc("/artifact", func(w http.ResponseWriter, r *http.Request) {
		if fake.artifactStatus != 0 {
			w.WriteHeader(fake.artifactStatus)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(fake.artifact)))
		flusher, _ := w.(http.Flusher)
		const chunk = 32 << 10
		for offset := 0; offset < len(fake.artifact); offset += chunk {
			end := offset + chunk
			if end > len(fake.artifact) {
				end = len(fake.artifact)
			}
			if _, err := w.Write(fake.artifact[offset:end]); err != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
			if fake.chunkDelay > 0 {
				select {
				case <-r.Context().Done():
					return
				case <-time.After(fake.chunkDelay):
				}
			}
		}
	})
	mux.HandleFunc("/sums", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, fake.sums)
	})
	fake.server = httptest.NewServer(mux)
	t.Cleanup(fake.server.Close)
	return fake
}

func newTestServiceAt(t *testing.T, fake *fakeReleaseServer, dir string) *Service {
	t.Helper()
	return NewService(Options{
		DataDir:        filepath.Join(dir, "data"),
		TempDir:        filepath.Join(dir, "tmp"),
		CurrentVersion: "0.0.3",
		GOOS:           "windows",
		GOARCH:         "amd64",
		BaseURL:        fake.server.URL,
		WebBaseURL:     fake.server.URL,
		HTTPClient:     fake.server.Client(),
	})
}

func newTestService(t *testing.T, fake *fakeReleaseServer) *Service {
	t.Helper()
	return newTestServiceAt(t, fake, t.TempDir())
}

func waitForStatus(t *testing.T, svc *Service, predicate func(Status) bool) Status {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		status := svc.Status()
		if predicate(status) {
			return status
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for updater status, last = %#v", svc.Status())
	return Status{}
}

func TestDownloadVerifiesArtifactAndMarksReady(t *testing.T) {
	artifact := []byte("fake zip payload for shareme")
	fake := newFakeReleaseServer(t, "v0.0.4", artifact)
	svc := newTestService(t, fake)

	if _, err := svc.Check(context.Background(), true); err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	status, err := svc.Download(context.Background())
	if err != nil {
		t.Fatalf("Download() error = %v", err)
	}
	if status.Phase != PhaseReady || status.Progress != 100 {
		t.Fatalf("unexpected status after download: %#v", status)
	}

	path, tag, ok := svc.ReadyArtifact()
	if !ok || tag != "v0.0.4" {
		t.Fatalf("ReadyArtifact() = %q, %q, %v", path, tag, ok)
	}
	if base := filepath.Base(path); base != "shareme-setup-0.0.4.exe" {
		t.Fatalf("ReadyArtifact() basename = %q, want shareme-setup-0.0.4.exe", base)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if string(content) != string(artifact) {
		t.Fatalf("downloaded artifact mismatch")
	}
}

func TestDownloadRejectsChecksumMismatch(t *testing.T) {
	fake := newFakeReleaseServer(t, "v0.0.4", []byte("payload"))
	fake.sums = strings.Repeat("0", 64) + "  " + fake.assetName() + "\n"
	svc := newTestService(t, fake)

	if _, err := svc.Check(context.Background(), true); err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	status, err := svc.Download(context.Background())
	if err == nil || !strings.Contains(err.Error(), "校验失败") {
		t.Fatalf("Download() error = %v, want checksum failure", err)
	}
	if status.Phase != PhaseError || !strings.Contains(status.Error, "校验失败") {
		t.Fatalf("unexpected status after checksum failure: %#v", status)
	}
	if _, _, ok := svc.ReadyArtifact(); ok {
		t.Fatal("ReadyArtifact() should be false after checksum failure")
	}
	artifactPath := filepath.Join(svc.opts.TempDir, "update", "shareme-setup-0.0.4.exe")
	if _, statErr := os.Stat(artifactPath); !os.IsNotExist(statErr) {
		t.Fatalf("expected tampered artifact to be removed, stat error = %v", statErr)
	}
}

func TestDownloadRejectsMissingChecksums(t *testing.T) {
	fake := newFakeReleaseServer(t, "v0.0.4", []byte("payload"))
	fake.omitSums = true
	svc := newTestService(t, fake)

	status, err := svc.Download(context.Background())
	if err == nil || !strings.Contains(err.Error(), checksumsAssetName) {
		t.Fatalf("Download() error = %v, want missing %s error", err, checksumsAssetName)
	}
	if status.Phase != PhaseError {
		t.Fatalf("unexpected status: %#v", status)
	}
}

func TestDownloadHTTPError(t *testing.T) {
	fake := newFakeReleaseServer(t, "v0.0.4", []byte("payload"))
	fake.artifactStatus = http.StatusInternalServerError
	svc := newTestService(t, fake)

	status, err := svc.Download(context.Background())
	if err == nil || !strings.Contains(err.Error(), "HTTP 500") {
		t.Fatalf("Download() error = %v, want HTTP error", err)
	}
	if status.Phase != PhaseError {
		t.Fatalf("unexpected status: %#v", status)
	}
}

func TestDownloadWhenUpToDate(t *testing.T) {
	fake := newFakeReleaseServer(t, "v0.0.3", []byte("payload"))
	svc := newTestService(t, fake)

	status, err := svc.Download(context.Background())
	if !errors.Is(err, errNoUpdate) {
		t.Fatalf("Download() error = %v, want errNoUpdate", err)
	}
	if status.Phase != PhaseUpToDate {
		t.Fatalf("unexpected status: %#v", status)
	}
}

func TestDownloadArtifactProgressMonotonic(t *testing.T) {
	artifact := make([]byte, 1<<20)
	for i := range artifact {
		artifact[i] = byte(i % 251)
	}
	fake := newFakeReleaseServer(t, "v0.0.4", artifact)

	var samples []float64
	destination := filepath.Join(t.TempDir(), "progress.bin")
	err := downloadArtifact(context.Background(), fake.server.Client(), fake.server.URL+"/artifact", destination, int64(len(artifact)), func(percent float64) {
		samples = append(samples, percent)
	})
	if err != nil {
		t.Fatalf("downloadArtifact() error = %v", err)
	}
	if len(samples) < 2 {
		t.Fatalf("expected multiple progress reports, got %#v", samples)
	}
	for i := 1; i < len(samples); i++ {
		if samples[i] < samples[i-1] {
			t.Fatalf("progress regressed: %#v", samples)
		}
	}
	if samples[len(samples)-1] != 100 {
		t.Fatalf("expected final progress 100, got %#v", samples)
	}
}

func TestDownloadCancelled(t *testing.T) {
	artifact := make([]byte, 1<<20)
	fake := newFakeReleaseServer(t, "v0.0.4", artifact)
	fake.chunkDelay = 5 * time.Millisecond
	svc := newTestService(t, fake)

	if _, err := svc.Check(context.Background(), true); err != nil {
		t.Fatalf("Check() error = %v", err)
	}

	type result struct {
		status Status
		err    error
	}
	done := make(chan result, 1)
	go func() {
		status, err := svc.Download(context.Background())
		done <- result{status: status, err: err}
	}()

	waitForStatus(t, svc, func(status Status) bool {
		return status.Phase == PhaseDownloading && status.Progress > 0
	})

	if _, err := svc.Check(context.Background(), true); err == nil || !strings.Contains(err.Error(), "下载中") {
		t.Fatalf("Check() during download error = %v, want busy error", err)
	}
	if !svc.CancelDownload() {
		t.Fatal("expected CancelDownload() to report an active download")
	}

	select {
	case res := <-done:
		if !errors.Is(res.err, context.Canceled) {
			t.Fatalf("Download() error = %v, want context.Canceled", res.err)
		}
		if res.status.Phase != PhaseAvailable || res.status.Progress != 0 {
			t.Fatalf("unexpected status after cancel: %#v", res.status)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for cancelled download")
	}

	if svc.CancelDownload() {
		t.Fatal("expected second CancelDownload() to return false")
	}
}

func TestDownloadUsesReleaseFetchedOnDemand(t *testing.T) {
	artifact := []byte("on demand payload")
	fake := newFakeReleaseServer(t, "v0.0.4", artifact)
	svc := newTestService(t, fake)

	// No prior Check(): Download must fetch the release itself.
	status, err := svc.Download(context.Background())
	if err != nil {
		t.Fatalf("Download() error = %v", err)
	}
	if status.Phase != PhaseReady {
		t.Fatalf("unexpected status: %#v", status)
	}
	if _, tag, ok := svc.ReadyArtifact(); !ok || tag != "v0.0.4" {
		t.Fatalf("ReadyArtifact() = %q, %v", tag, ok)
	}
}
