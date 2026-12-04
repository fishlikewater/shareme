package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"shareme/backend/internal/api"
	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/config"
	"shareme/backend/internal/device"
	"shareme/backend/internal/security"
)

func TestRunReturnsBootError(t *testing.T) {
	expectedErr := errors.New("boot failed")

	err := run(context.Background(), discardLogger(), func(context.Context) (runtimeProcess, error) {
		return nil, expectedErr
	}, func(runtimeProcess, *log.Logger) localUIHost {
		t.Fatal("local ui factory should not be called")
		return nil
	})

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected boot error, got %v", err)
	}
	if !strings.Contains(err.Error(), "boot runtime process") {
		t.Fatalf("expected boot error context, got %v", err)
	}
}

func TestRunReturnsLocalUIStartErrorAndClosesProcess(t *testing.T) {
	expectedErr := errors.New("ui start failed")
	process := &stubRuntimeProcess{
		errs: make(chan error),
	}

	err := run(context.Background(), discardLogger(), func(context.Context) (runtimeProcess, error) {
		return process, nil
	}, func(runtimeProcess, *log.Logger) localUIHost {
		return &stubLocalUIHost{startErr: expectedErr}
	})

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected local ui start error, got %v", err)
	}
	if !strings.Contains(err.Error(), "start localhost web ui") {
		t.Fatalf("expected local ui error context, got %v", err)
	}
	if process.closeCalls != 1 {
		t.Fatalf("expected process.Close to be called once, got %d", process.closeCalls)
	}
}

func TestRunClosesProcessOnContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	process := &stubRuntimeProcess{
		cfg: config.AppConfig{
			DeviceName:          "office-pc",
			DataDir:             "C:/shareme",
			AgentTCPPort:        19090,
			LocalHTTPPort:       52350,
			DiscoveryUDPPort:    19091,
			AcceleratedDataPort: 19092,
		},
		errs: make(chan error),
	}
	done := make(chan error, 1)

	go func() {
		done <- run(ctx, discardLogger(), func(context.Context) (runtimeProcess, error) {
			return process, nil
		}, func(runtimeProcess, *log.Logger) localUIHost {
			return &stubLocalUIHost{url: "http://127.0.0.1:52350/"}
		})
	}()

	cancel()

	if err := <-done; err != nil {
		t.Fatalf("expected nil error on context cancel, got %v", err)
	}
	if process.closeCalls != 1 {
		t.Fatalf("expected process.Close to be called once, got %d", process.closeCalls)
	}
}

func TestRunReturnsAsyncErrorAndClosesProcess(t *testing.T) {
	expectedErr := errors.New("async failed")
	process := &stubRuntimeProcess{
		errs: make(chan error, 1),
	}
	process.errs <- expectedErr

	err := run(context.Background(), discardLogger(), func(context.Context) (runtimeProcess, error) {
		return process, nil
	}, func(runtimeProcess, *log.Logger) localUIHost {
		return &stubLocalUIHost{url: "http://127.0.0.1:52350/"}
	})

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected async error, got %v", err)
	}
	if !strings.Contains(err.Error(), "runtime host async error") {
		t.Fatalf("expected async error context, got %v", err)
	}
	if process.closeCalls != 1 {
		t.Fatalf("expected process.Close to be called once, got %d", process.closeCalls)
	}
}

func TestRunLogsLocalhostWebUIAddress(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	process := &stubRuntimeProcess{
		cfg: config.AppConfig{
			DeviceName:          "office-pc",
			DataDir:             "C:/shareme",
			AgentTCPPort:        19090,
			LocalHTTPPort:       52350,
			DiscoveryUDPPort:    19091,
			AcceleratedDataPort: 19092,
		},
		errs: make(chan error),
	}
	localUIHostStub := &stubLocalUIHost{url: "http://127.0.0.1:52350/"}
	var output bytes.Buffer
	logger := log.New(&output, "", 0)

	done := make(chan error, 1)
	go func() {
		done <- run(
			ctx,
			logger,
			func(context.Context) (runtimeProcess, error) { return process, nil },
			func(runtimeProcess, *log.Logger) localUIHost { return localUIHostStub },
		)
	}()

	time.Sleep(50 * time.Millisecond)
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if !strings.Contains(output.String(), "http://127.0.0.1:52350/") {
		t.Fatalf("expected localhost url in output, got %q", output.String())
	}
}

func TestHeadlessProcessSmoke(t *testing.T) {
	if os.Getenv("SHAREME_HEADLESS_HELPER") == "1" {
		main()
		return
	}

	dataDir := filepath.Join(t.TempDir(), "headless-runtime")
	agentPort := reserveTCPPort(t)
	localHTTPPort := reserveTCPPort(t)
	acceleratedPort := reserveTCPPort(t)
	discoveryPort := reserveUDPPort(t)
	apiPort := reserveTCPPort(t)

	cmd := exec.Command(os.Args[0], "-test.run=TestHeadlessProcessSmoke")
	cmd.Env = append(os.Environ(),
		"SHAREME_HEADLESS_HELPER=1",
		"SHAREME_DATA_DIR="+dataDir,
		"SHAREME_AGENT_TCP_PORT="+strconv.Itoa(agentPort),
		"SHAREME_LOCAL_HTTP_PORT="+strconv.Itoa(localHTTPPort),
		"SHAREME_ACCELERATED_DATA_PORT="+strconv.Itoa(acceleratedPort),
		"SHAREME_DISCOVERY_UDP_PORT="+strconv.Itoa(discoveryPort),
		"SHAREME_DISCOVERY_LISTEN_ADDR=127.0.0.1:"+strconv.Itoa(discoveryPort),
		"SHAREME_DISCOVERY_BROADCAST_ADDR=127.0.0.1:"+strconv.Itoa(discoveryPort),
		"SHAREME_API_LISTEN_ADDR=127.0.0.1:"+strconv.Itoa(apiPort),
		"SHAREME_API_TOKEN=smoke-token",
	)

	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output

	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper process: %v", err)
	}

	exitCh := make(chan error, 1)
	go func() {
		exitCh <- cmd.Wait()
	}()

	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		select {
		case <-exitCh:
		case <-time.After(3 * time.Second):
		}
	})

	waitForPath(t, filepath.Join(dataDir, "config.json"), 8*time.Second, &output)
	waitForPath(t, filepath.Join(dataDir, "local-device.json"), 8*time.Second, &output)
	waitForPath(t, filepath.Join(dataDir, "shareme.db"), 8*time.Second, &output)
	waitForHTTPReady(t, "http://127.0.0.1:"+strconv.Itoa(localHTTPPort)+"/api/bootstrap", 8*time.Second, &output)

	// 服务端 TLS 要求客户端证书，curl/PowerShell 的 Schannel 不接受 Ed25519
	// 证书，因此用与集成测试一致的 Go HTTPS 客户端验证 REST 端点。
	localDevice, err := device.EnsureLocalDevice(filepath.Join(dataDir, "local-device.json"), "headless-smoke")
	if err != nil {
		t.Fatalf("load local device: %v", err)
	}
	clientCertificate, err := security.BuildTLSCertificate(localDevice)
	if err != nil {
		t.Fatalf("build client certificate: %v", err)
	}
	client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: security.NewClientTLSConfig(clientCertificate, ""),
		},
		Timeout: 5 * time.Second,
	}
	apiBase := "https://127.0.0.1:" + strconv.Itoa(apiPort)

	waitForHTTPSStatus(t, client, apiBase+"/v1/health", "", http.StatusOK, 8*time.Second, &output)
	waitForHTTPSStatus(t, client, apiBase+"/v1/bootstrap", "Bearer smoke-token", http.StatusOK, 8*time.Second, &output)

	response, err := client.Get(apiBase + "/v1/bootstrap")
	if err != nil {
		t.Fatalf("bootstrap without token: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", response.StatusCode)
	}

	assertProcessStillRunning(t, exitCh, &output)
	time.Sleep(300 * time.Millisecond)
	assertProcessStillRunning(t, exitCh, &output)
}

func discardLogger() *log.Logger {
	return log.New(io.Discard, "", 0)
}

func waitForPath(t *testing.T, path string, timeout time.Duration, output *bytes.Buffer) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}

	t.Fatalf("path %s was not created in time\noutput:\n%s", path, output.String())
}

func waitForHTTPReady(t *testing.T, url string, timeout time.Duration, output *bytes.Buffer) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		response, err := http.Get(url)
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}

	t.Fatalf("url %s was not ready in time\noutput:\n%s", url, output.String())
}

func waitForHTTPSStatus(t *testing.T, client *http.Client, url string, authorization string, status int, timeout time.Duration, output *bytes.Buffer) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		request, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			t.Fatalf("build request for %s: %v", url, err)
		}
		if authorization != "" {
			request.Header.Set("Authorization", authorization)
		}
		response, err := client.Do(request)
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == status {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}

	t.Fatalf("url %s did not return %d in time\noutput:\n%s", url, status, output.String())
}

func assertProcessStillRunning(t *testing.T, exitCh <-chan error, output *bytes.Buffer) {
	t.Helper()

	select {
	case err := <-exitCh:
		t.Fatalf("helper process exited early: %v\noutput:\n%s", err, output.String())
	default:
	}
}

func reserveTCPPort(t *testing.T) int {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve tcp port: %v", err)
	}
	defer listener.Close()

	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("unexpected tcp addr type %T", listener.Addr())
	}
	return addr.Port
}

func reserveUDPPort(t *testing.T) int {
	t.Helper()

	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve udp port: %v", err)
	}
	defer conn.Close()

	addr, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok {
		t.Fatalf("unexpected udp addr type %T", conn.LocalAddr())
	}
	return addr.Port
}

type stubRuntimeProcess struct {
	mu         sync.Mutex
	cfg        config.AppConfig
	errs       chan error
	bus        *api.EventBus
	runtimeSvc *appruntime.RuntimeService
	closeCalls int
}

func (s *stubRuntimeProcess) Close(context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeCalls++
	return nil
}

func (s *stubRuntimeProcess) Errors() <-chan error {
	return s.errs
}

func (s *stubRuntimeProcess) RuntimeService() *appruntime.RuntimeService {
	return s.runtimeSvc
}

func (s *stubRuntimeProcess) Bus() *api.EventBus {
	return s.bus
}

func (s *stubRuntimeProcess) Config() config.AppConfig {
	return s.cfg
}

type stubLocalUIHost struct {
	url      string
	startErr error
}

func (s *stubLocalUIHost) Start(context.Context) error { return s.startErr }

func (s *stubLocalUIHost) Close(context.Context) error { return nil }

func (s *stubLocalUIHost) URL() string { return s.url }
