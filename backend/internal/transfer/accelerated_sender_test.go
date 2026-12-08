package transfer

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"shareme/backend/internal/protocol"
)

func TestAcceleratedStripingControllerMovesAcrossDiscreteLevels(t *testing.T) {
	controller := NewAcceleratedStripingController(1, 8)

	if controller.Current() != 1 {
		t.Fatalf("expected initial striping level 1, got %d", controller.Current())
	}

	controller.Observe(AcceleratedStripingWindow{
		BytesTransferred: 100,
		Duration:         time.Second,
	})
	if next := controller.Observe(AcceleratedStripingWindow{
		BytesTransferred: 130,
		Duration:         time.Second,
	}); next != 2 {
		t.Fatalf("expected controller to scale up to 2, got %d", next)
	}
	if next := controller.Observe(AcceleratedStripingWindow{
		BytesTransferred: 260,
		Duration:         time.Second,
	}); next != 4 {
		t.Fatalf("expected controller to scale up to 4, got %d", next)
	}
	if next := controller.Observe(AcceleratedStripingWindow{
		BytesTransferred: 240,
		Duration:         time.Second,
		SenderBlocked:    true,
	}); next != 2 {
		t.Fatalf("expected sender blocking to scale down to 2, got %d", next)
	}
	if next := controller.Observe(AcceleratedStripingWindow{
		BytesTransferred: 220,
		Duration:         time.Second,
		ReceiverBacklog:  true,
	}); next != 1 {
		t.Fatalf("expected receiver backlog to scale down to 1, got %d", next)
	}
}

func TestAcceleratedStripingControllerNeedsTwoThroughputDeclinesBeforeStepDown(t *testing.T) {
	controller := NewAcceleratedStripingController(2, 2)

	controller.Observe(AcceleratedStripingWindow{
		BytesTransferred: 100,
		Duration:         time.Second,
	})
	if next := controller.Observe(AcceleratedStripingWindow{
		BytesTransferred: 89,
		Duration:         time.Second,
	}); next != 2 {
		t.Fatalf("expected single throughput dip to keep striping at 2, got %d", next)
	}
	if next := controller.Observe(AcceleratedStripingWindow{
		BytesTransferred: 80,
		Duration:         time.Second,
	}); next != 1 {
		t.Fatalf("expected repeated throughput decline to scale down to 1, got %d", next)
	}
}

func TestAcceleratedSenderStreamsFromOSFile(t *testing.T) {
	payload := bytes.Repeat([]byte("0123456789abcdef"), 640)
	sourcePath := filepath.Join(t.TempDir(), "source.bin")
	if err := os.WriteFile(sourcePath, payload, 0o600); err != nil {
		t.Fatalf("write source file: %v", err)
	}
	file, err := os.Open(sourcePath)
	if err != nil {
		t.Fatalf("open source file: %v", err)
	}
	defer file.Close()

	receiver, err := NewAcceleratedReceiver(t.TempDir(), "payload.bin", int64(len(payload)), 1024)
	if err != nil {
		t.Fatalf("new accelerated receiver: %v", err)
	}
	defer receiver.Cleanup()

	address := startAcceleratedTestListener(t, receiver, "session-file", "token-file")
	sender := NewAcceleratedSender(
		func(ctx context.Context, _ int, _ protocol.AcceleratedPrepareResponse) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", address)
		},
		NewAcceleratedStripingController(2, 4),
	)

	if err := sender.Send(context.Background(), file, int64(len(payload)), protocol.AcceleratedPrepareResponse{
		SessionID:      "session-file",
		TransferToken:  "token-file",
		ChunkSize:      1024,
		InitialStripes: 2,
		MaxStripes:     4,
	}); err != nil {
		t.Fatalf("accelerated send from os file: %v", err)
	}

	waitForAcceleratedReceiverBytes(t, receiver, int64(len(payload)))
	finalPath, err := receiver.Complete(acceleratedReceiverSHA256Hex(payload))
	if err != nil {
		t.Fatalf("complete accelerated receive: %v", err)
	}
	content, err := os.ReadFile(finalPath)
	if err != nil {
		t.Fatalf("read final file: %v", err)
	}
	if !bytes.Equal(content, payload) {
		t.Fatalf("received payload mismatch: got %d bytes", len(content))
	}
}

func TestAcceleratedSenderStreamingUsesPersistentLanes(t *testing.T) {
	payload := bytes.Repeat([]byte("streaming-lane-"), 512)
	receiver, err := NewAcceleratedReceiver(t.TempDir(), "payload.bin", int64(len(payload)), 1024)
	if err != nil {
		t.Fatalf("new accelerated receiver: %v", err)
	}
	defer receiver.Cleanup()
	address := startAcceleratedTestListener(t, receiver, "session-stream", "token-stream")

	var dialCount atomic.Int32
	sender := NewAcceleratedSender(
		func(ctx context.Context, _ int, _ protocol.AcceleratedPrepareResponse) (net.Conn, error) {
			dialCount.Add(1)
			return (&net.Dialer{}).DialContext(ctx, "tcp", address)
		},
		NewAcceleratedStripingController(2, 2),
	)

	if err := sender.Send(context.Background(), bytes.NewReader(payload), int64(len(payload)), protocol.AcceleratedPrepareResponse{
		SessionID:             "session-stream",
		TransferToken:         "token-stream",
		ChunkSize:             1024,
		InitialStripes:        2,
		MaxStripes:            2,
		MaxInFlightBytes:      4096,
		AdaptivePolicyVersion: SessionStreamingPolicyVersion,
	}); err != nil {
		t.Fatalf("accelerated streaming send: %v", err)
	}

	waitForAcceleratedReceiverBytes(t, receiver, int64(len(payload)))
	finalPath, err := receiver.Complete(acceleratedReceiverSHA256Hex(payload))
	if err != nil {
		t.Fatalf("complete accelerated receive: %v", err)
	}
	content, err := os.ReadFile(finalPath)
	if err != nil {
		t.Fatalf("read final file: %v", err)
	}
	if !bytes.Equal(content, payload) {
		t.Fatalf("received payload mismatch: got %d bytes", len(content))
	}
	if got := dialCount.Load(); got > 2 {
		t.Fatalf("expected persistent lanes to dial at most twice, got %d", got)
	}
}

func TestAcceleratedSenderStreamingPipelinesFrames(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen scripted receiver: %v", err)
	}
	defer listener.Close()

	serverErrCh := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			serverErrCh <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		if _, err := ReadAcceleratedHello(conn); err != nil {
			serverErrCh <- err
			return
		}
		var acks []AcceleratedAckFrame
		for index := 0; index < 2; index++ {
			offset, length, err := ReadAcceleratedDataFrameHeader(conn)
			if err != nil {
				serverErrCh <- err
				return
			}
			if _, err := io.CopyN(io.Discard, conn, length); err != nil {
				serverErrCh <- err
				return
			}
			acks = append(acks, AcceleratedAckFrame{Offset: offset, Length: length})
		}
		for _, ack := range acks {
			if err := WriteAcceleratedAckFrame(conn, ack); err != nil {
				serverErrCh <- err
				return
			}
		}
		serverErrCh <- nil
	}()

	sender := NewAcceleratedSender(
		func(ctx context.Context, _ int, _ protocol.AcceleratedPrepareResponse) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", listener.Addr().String())
		},
		NewAcceleratedStripingController(1, 1),
	)

	sendErrCh := make(chan error, 1)
	go func() {
		sendErrCh <- sender.Send(context.Background(), bytes.NewReader([]byte("abcdefgh")), 8, protocol.AcceleratedPrepareResponse{
			SessionID:             "session-pipe",
			TransferToken:         "token-pipe",
			ChunkSize:             4,
			InitialStripes:        1,
			MaxStripes:            1,
			MaxInFlightBytes:      16,
			AdaptivePolicyVersion: SessionStreamingPolicyVersion,
		})
	}()

	select {
	case err := <-sendErrCh:
		if err != nil {
			t.Fatalf("streaming send error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("expected sender to pipeline the second frame before the first ack")
	}
	if err := <-serverErrCh; err != nil {
		t.Fatalf("scripted receiver error = %v", err)
	}
}

type dropAfterFirstWriteConn struct {
	net.Conn
	writes int
}

func (c *dropAfterFirstWriteConn) Write(p []byte) (int, error) {
	c.writes++
	if c.writes > 1 {
		_ = c.Conn.Close()
		return 0, io.ErrClosedPipe
	}
	return c.Conn.Write(p)
}

func TestAcceleratedSenderStreamingRetriesDroppedLane(t *testing.T) {
	payload := bytes.Repeat([]byte("lane-drop-"), 128)
	receiver, err := NewAcceleratedReceiver(t.TempDir(), "payload.bin", int64(len(payload)), 1024)
	if err != nil {
		t.Fatalf("new accelerated receiver: %v", err)
	}
	defer receiver.Cleanup()
	address := startAcceleratedTestListener(t, receiver, "session-drop", "token-drop")

	var dialCount atomic.Int32
	sender := NewAcceleratedSender(
		func(ctx context.Context, _ int, _ protocol.AcceleratedPrepareResponse) (net.Conn, error) {
			conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
			if err != nil {
				return nil, err
			}
			if dialCount.Add(1) == 1 {
				return &dropAfterFirstWriteConn{Conn: conn}, nil
			}
			return conn, nil
		},
		NewAcceleratedStripingController(1, 1),
	)

	if err := sender.Send(context.Background(), bytes.NewReader(payload), int64(len(payload)), protocol.AcceleratedPrepareResponse{
		SessionID:             "session-drop",
		TransferToken:         "token-drop",
		ChunkSize:             1024,
		InitialStripes:        1,
		MaxStripes:            1,
		MaxInFlightBytes:      2048,
		AdaptivePolicyVersion: SessionStreamingPolicyVersion,
	}); err != nil {
		t.Fatalf("accelerated streaming send with lane drop: %v", err)
	}

	waitForAcceleratedReceiverBytes(t, receiver, int64(len(payload)))
	if _, err := receiver.Complete(acceleratedReceiverSHA256Hex(payload)); err != nil {
		t.Fatalf("complete accelerated receive: %v", err)
	}
	if got := dialCount.Load(); got < 2 {
		t.Fatalf("expected lane retry to redial, got %d dials", got)
	}
}

func TestAcceleratedSenderStreamingHandlesFastAcks(t *testing.T) {
	// net.Pipe 是同步管道：对端在写入返回前就可能回 ACK，能确定性暴露
	// “期望登记晚于 ACK 到达” 的竞态。
	clientEnd, serverEnd := net.Pipe()
	defer serverEnd.Close()

	peerDone := make(chan struct{})
	go func() {
		defer close(peerDone)
		if _, err := ReadAcceleratedHello(serverEnd); err != nil {
			return
		}
		for {
			offset, length, err := ReadAcceleratedDataFrameHeader(serverEnd)
			if err != nil {
				return
			}
			if _, err := io.CopyN(io.Discard, serverEnd, length); err != nil {
				return
			}
			if err := WriteAcceleratedAckFrame(serverEnd, AcceleratedAckFrame{Offset: offset, Length: length}); err != nil {
				return
			}
		}
	}()

	sender := NewAcceleratedSender(
		func(context.Context, int, protocol.AcceleratedPrepareResponse) (net.Conn, error) {
			return clientEnd, nil
		},
		NewAcceleratedStripingController(1, 1),
	)

	payload := bytes.Repeat([]byte("fast-ack-"), 20)
	if err := sender.Send(context.Background(), bytes.NewReader(payload), int64(len(payload)), protocol.AcceleratedPrepareResponse{
		SessionID:             "session-fast-ack",
		TransferToken:         "token-fast-ack",
		ChunkSize:             8,
		InitialStripes:        1,
		MaxStripes:            1,
		MaxInFlightBytes:      16,
		AdaptivePolicyVersion: SessionStreamingPolicyVersion,
	}); err != nil {
		t.Fatalf("streaming send against fast ack peer: %v", err)
	}
	<-peerDone
}

func TestAcceleratedSenderStreamsFileThroughDedicatedTCPListener(t *testing.T) {
	payload := []byte("abcdefghijkl")
	receiver, err := NewAcceleratedReceiver(t.TempDir(), "payload.bin", int64(len(payload)), 4)
	if err != nil {
		t.Fatalf("new accelerated receiver: %v", err)
	}
	defer receiver.Cleanup()

	address := startAcceleratedTestListener(t, receiver, "session-send", "token-send")

	var dialCount atomic.Int32
	sender := NewAcceleratedSender(
		func(ctx context.Context, laneIndex int, _ protocol.AcceleratedPrepareResponse) (net.Conn, error) {
			dialCount.Add(1)
			return (&net.Dialer{}).DialContext(ctx, "tcp", address)
		},
		NewAcceleratedStripingController(2, 8),
	)

	err = sender.Send(context.Background(), bytes.NewReader(payload), int64(len(payload)), protocol.AcceleratedPrepareResponse{
		SessionID:      "session-send",
		TransferToken:  "token-send",
		ChunkSize:      4,
		InitialStripes: 2,
		MaxStripes:     8,
	})
	if err != nil {
		t.Fatalf("accelerated send: %v", err)
	}

	waitForAcceleratedReceiverBytes(t, receiver, int64(len(payload)))

	finalPath, err := receiver.Complete(acceleratedReceiverSHA256Hex(payload))
	if err != nil {
		t.Fatalf("complete accelerated receive: %v", err)
	}
	content, err := os.ReadFile(finalPath)
	if err != nil {
		t.Fatalf("read committed file: %v", err)
	}
	if string(content) != string(payload) {
		t.Fatalf("unexpected committed payload: %q", string(content))
	}
	if dialCount.Load() < 2 {
		t.Fatalf("expected dedicated sender to open multiple TCP lanes, got %d", dialCount.Load())
	}
}

func TestAcceleratedSenderWaitsForReceiverAckBeforeCommitting(t *testing.T) {
	payload := []byte("abcd")
	ackObserved := make(chan struct{})
	ackReleased := make(chan struct{})
	address := startAcceleratedAckServer(t, func(conn net.Conn) error {
		defer conn.Close()

		if _, err := ReadAcceleratedHello(conn); err != nil {
			return err
		}
		frame, err := ReadAcceleratedDataFrame(conn)
		if err != nil {
			return err
		}
		close(ackObserved)
		<-ackReleased
		return WriteAcceleratedAckFrame(conn, AcceleratedAckFrame{
			Offset: frame.Offset,
			Length: int64(len(frame.Payload)),
		})
	})

	var committed atomic.Int64
	sender := NewAcceleratedSender(func(ctx context.Context, laneIndex int, _ protocol.AcceleratedPrepareResponse) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", address)
	}, NewAcceleratedStripingController(1, 1))
	sender.SetOnChunkCommitted(func(delta int64) {
		committed.Add(delta)
	})

	errCh := make(chan error, 1)
	go func() {
		errCh <- sender.Send(context.Background(), bytes.NewReader(payload), int64(len(payload)), protocol.AcceleratedPrepareResponse{
			SessionID:        "session-ack",
			TransferToken:    "token-ack",
			ChunkSize:        4,
			InitialStripes:   1,
			MaxStripes:       1,
			MaxInFlightBytes: 4,
			AckTimeoutMillis: 500,
		})
	}()

	select {
	case <-ackObserved:
	case <-time.After(time.Second):
		t.Fatal("expected sender to wait for receiver ack")
	}
	if committed.Load() != 0 {
		t.Fatalf("expected committed bytes to remain 0 before ack, got %d", committed.Load())
	}

	close(ackReleased)
	if err := <-errCh; err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if committed.Load() != int64(len(payload)) {
		t.Fatalf("expected committed bytes after receiver ack, got %d", committed.Load())
	}
}

func TestAcceleratedSenderFailsWhenReceiverAckTimesOut(t *testing.T) {
	address := startAcceleratedAckServer(t, func(conn net.Conn) error {
		defer conn.Close()

		if _, err := ReadAcceleratedHello(conn); err != nil {
			return err
		}
		if _, err := ReadAcceleratedDataFrame(conn); err != nil {
			return err
		}
		time.Sleep(300 * time.Millisecond)
		return nil
	})

	sender := NewAcceleratedSender(func(ctx context.Context, laneIndex int, _ protocol.AcceleratedPrepareResponse) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", address)
	}, NewAcceleratedStripingController(1, 1))

	err := sender.Send(context.Background(), bytes.NewReader([]byte("abcd")), 4, protocol.AcceleratedPrepareResponse{
		SessionID:        "session-timeout",
		TransferToken:    "token-timeout",
		ChunkSize:        4,
		InitialStripes:   1,
		MaxStripes:       1,
		MaxInFlightBytes: 4,
		AckTimeoutMillis: 50,
	})
	if err == nil || !strings.Contains(err.Error(), "ack") {
		t.Fatalf("expected ack timeout error, got %v", err)
	}
}

func TestAcceleratedSenderRetriesChunkAfterAckTimeout(t *testing.T) {
	payload := []byte("abcd")
	var attempts atomic.Int32
	address := startAcceleratedAckServer(t, func(conn net.Conn) error {
		defer conn.Close()

		if _, err := ReadAcceleratedHello(conn); err != nil {
			return err
		}
		frame, err := ReadAcceleratedDataFrame(conn)
		if err != nil {
			return err
		}
		// 第一次模拟链路抖动：吞掉数据帧且不回 ACK，触发发送方超时重试；
		// 接收端对已提交 offset 幂等，重发安全。
		if attempts.Add(1) == 1 {
			time.Sleep(200 * time.Millisecond)
			return nil
		}
		return WriteAcceleratedAckFrame(conn, AcceleratedAckFrame{
			Offset: frame.Offset,
			Length: int64(len(frame.Payload)),
		})
	})

	var committed atomic.Int64
	sender := NewAcceleratedSender(func(ctx context.Context, laneIndex int, _ protocol.AcceleratedPrepareResponse) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", address)
	}, NewAcceleratedStripingController(1, 1))
	sender.SetOnChunkCommitted(func(delta int64) {
		committed.Add(delta)
	})

	err := sender.Send(context.Background(), bytes.NewReader(payload), int64(len(payload)), protocol.AcceleratedPrepareResponse{
		SessionID:        "session-retry",
		TransferToken:    "token-retry",
		ChunkSize:        4,
		InitialStripes:   1,
		MaxStripes:       1,
		MaxInFlightBytes: 4,
		AckTimeoutMillis: 60,
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if attempts.Load() < 2 {
		t.Fatalf("expected receiver to see at least 2 attempts, got %d", attempts.Load())
	}
	if committed.Load() != int64(len(payload)) {
		t.Fatalf("expected all bytes committed after retry, got %d", committed.Load())
	}
}

func TestAcceleratedSenderSucceedsWhenReceiverAckIsSlowButContinuous(t *testing.T) {
	payload := []byte("abcdefgh")
	address := startAcceleratedAckServer(t, func(conn net.Conn) error {
		defer conn.Close()

		if _, err := ReadAcceleratedHello(conn); err != nil {
			return err
		}
		frame, err := ReadAcceleratedDataFrame(conn)
		if err != nil {
			return err
		}
		time.Sleep(40 * time.Millisecond)
		return WriteAcceleratedAckFrame(conn, AcceleratedAckFrame{
			Offset: frame.Offset,
			Length: int64(len(frame.Payload)),
		})
	})

	var committed atomic.Int64
	sender := NewAcceleratedSender(func(ctx context.Context, laneIndex int, _ protocol.AcceleratedPrepareResponse) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", address)
	}, NewAcceleratedStripingController(2, 2))
	sender.SetOnChunkCommitted(func(delta int64) {
		committed.Add(delta)
	})

	err := sender.Send(context.Background(), bytes.NewReader(payload), int64(len(payload)), protocol.AcceleratedPrepareResponse{
		SessionID:        "session-slow-ack",
		TransferToken:    "token-slow-ack",
		ChunkSize:        4,
		InitialStripes:   2,
		MaxStripes:       2,
		MaxInFlightBytes: 4,
		AckTimeoutMillis: 250,
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if committed.Load() != int64(len(payload)) {
		t.Fatalf("expected all bytes committed after slow but continuous acks, got %d", committed.Load())
	}
}

func TestAcceleratedSenderDoesNotTreatFullWindowAsReceiverBacklog(t *testing.T) {
	payload := []byte("abcdefghijklmnop")
	address := startAcceleratedAckServer(t, func(conn net.Conn) error {
		defer conn.Close()

		if _, err := ReadAcceleratedHello(conn); err != nil {
			return err
		}
		frame, err := ReadAcceleratedDataFrame(conn)
		if err != nil {
			return err
		}
		return WriteAcceleratedAckFrame(conn, AcceleratedAckFrame{
			Offset: frame.Offset,
			Length: int64(len(frame.Payload)),
		})
	})

	controller := NewAcceleratedStripingController(2, 2)
	sender := NewAcceleratedSender(func(ctx context.Context, laneIndex int, _ protocol.AcceleratedPrepareResponse) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", address)
	}, controller)

	if err := sender.Send(context.Background(), bytes.NewReader(payload), int64(len(payload)), protocol.AcceleratedPrepareResponse{
		SessionID:        "session-full-window",
		TransferToken:    "token-full-window",
		ChunkSize:        4,
		InitialStripes:   2,
		MaxStripes:       2,
		MaxInFlightBytes: 8,
		AckTimeoutMillis: 2000,
	}); err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	if controller.Current() != 2 {
		t.Fatalf("expected striping to remain at 2 when batches only fill the allowed window, got %d", controller.Current())
	}
}

func TestAcceleratedSenderDoesNotTreatHealthyFullWindowAckAsReceiverBacklog(t *testing.T) {
	payload := []byte("abcdefghijklmnop")
	address := startAcceleratedAckServer(t, func(conn net.Conn) error {
		defer conn.Close()

		if _, err := ReadAcceleratedHello(conn); err != nil {
			return err
		}
		frame, err := ReadAcceleratedDataFrame(conn)
		if err != nil {
			return err
		}
		time.Sleep(40 * time.Millisecond)
		return WriteAcceleratedAckFrame(conn, AcceleratedAckFrame{
			Offset: frame.Offset,
			Length: int64(len(frame.Payload)),
		})
	})

	controller := NewAcceleratedStripingController(2, 2)
	sender := NewAcceleratedSender(func(ctx context.Context, laneIndex int, _ protocol.AcceleratedPrepareResponse) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", address)
	}, controller)

	if err := sender.Send(context.Background(), bytes.NewReader(payload), int64(len(payload)), protocol.AcceleratedPrepareResponse{
		SessionID:        "session-healthy-full-window",
		TransferToken:    "token-healthy-full-window",
		ChunkSize:        4,
		InitialStripes:   2,
		MaxStripes:       2,
		MaxInFlightBytes: 8,
		AckTimeoutMillis: 2000,
	}); err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	if controller.Current() != 2 {
		t.Fatalf("expected striping to remain at 2 when full-window ack stays healthy, got %d", controller.Current())
	}
}

func startAcceleratedAckServer(t *testing.T, handler func(net.Conn) error) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen accelerated ack server: %v", err)
	}

	done := make(chan struct{})
	var wg sync.WaitGroup
	go func() {
		defer close(done)
		for {
			conn, err := listener.Accept()
			if err != nil {
				if ne, ok := err.(net.Error); ok && ne.Temporary() {
					continue
				}
				if strings.Contains(err.Error(), "closed") {
					return
				}
				return
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := handler(conn); err != nil && !errorsIsEOF(err) {
					t.Errorf("accelerated ack server handler: %v", err)
				}
			}()
		}
	}()

	t.Cleanup(func() {
		_ = listener.Close()
		wg.Wait()
		<-done
	})

	return listener.Addr().String()
}

func errorsIsEOF(err error) bool {
	return err == nil || err == io.EOF
}
