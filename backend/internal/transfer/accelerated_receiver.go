package transfer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sort"
	"sync"
	"time"
)

type acceleratedWindow struct {
	offset int64
	length int64
}

type AcceleratedReceiver struct {
	dir       string
	fileName  string
	totalSize int64
	chunkSize int64

	tempPath   string
	file       *os.File
	closing    bool
	finalizing bool

	laneIdleTimeout time.Duration

	mu               sync.Mutex
	idle             *sync.Cond
	windows          map[int64]int64
	acked            map[int64]int64
	inFlight         map[int64]bool
	coverage         []bool
	bytesWritten     int64
	onFrameCommitted func(int64)
}

var (
	errAcceleratedReceiverClosed = errors.New("accelerated receiver already closed")
	acceleratedReceiverSyncFile  = func(file *os.File) error { return file.Sync() }
	acceleratedReceiverHashFile  = acceleratedFileSHA256Hex
	acceleratedReceiverWriteAt   = func(file *os.File, payload []byte, offset int64) (int, error) {
		return file.WriteAt(payload, offset)
	}
	acceleratedReceiverStreamFrame = func(conn io.Reader, file *os.File, offset, length int64) error {
		return streamConnToFileRange(conn, file, offset, length)
	}
)

func NewAcceleratedReceiver(dir string, fileName string, totalSize int64, chunkSize int64) (*AcceleratedReceiver, error) {
	if totalSize <= 0 {
		return nil, fmt.Errorf("invalid total size: %d", totalSize)
	}
	if chunkSize <= 0 {
		return nil, fmt.Errorf("invalid chunk size: %d", chunkSize)
	}
	file, safeFileName, tempPath, err := createStagedDownloadFile(dir, fileName, totalSize)
	if err != nil {
		return nil, err
	}

	coverageSize := int((totalSize + chunkSize - 1) / chunkSize)
	receiver := &AcceleratedReceiver{
		dir:       dir,
		fileName:  safeFileName,
		totalSize: totalSize,
		chunkSize: chunkSize,
		tempPath:  tempPath,
		file:      file,
		windows:   make(map[int64]int64),
		acked:     make(map[int64]int64),
		inFlight:  make(map[int64]bool),
		coverage:  make([]bool, coverageSize),
	}
	receiver.idle = sync.NewCond(&receiver.mu)
	return receiver, nil
}

func (r *AcceleratedReceiver) SetOnFrameCommitted(onFrameCommitted func(int64)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.onFrameCommitted = onFrameCommitted
}

// SetLaneIdleTimeout 设置 lane 连接两帧之间的空闲上限（流水模式下线回收）。
func (r *AcceleratedReceiver) SetLaneIdleTimeout(timeout time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.laneIdleTimeout = timeout
}

func (r *AcceleratedReceiver) ReceiveFrame(offset int64, payload []byte) (int64, error) {
	if offset < 0 {
		return 0, fmt.Errorf("invalid frame offset: %d", offset)
	}
	if len(payload) == 0 {
		return 0, fmt.Errorf("invalid frame payload length: %d", len(payload))
	}
	return r.receiveFrame(offset, int64(len(payload)), nil, func(store *os.File) (int64, error) {
		written, err := acceleratedReceiverWriteAt(store, payload, offset)
		return int64(written), err
	})
}

// ReceiveFrameStream 从 conn 流式读取恰好 length 字节写入 offset；每帧使用
// 独占的写句柄——Linux 上 (*os.File).ReadFrom 会走 splice，且 Windows 上
// 完成后即可关闭句柄，不阻塞 Commit 的文件改名。幂等与 inFlight 语义与
// ReceiveFrame 一致。
func (r *AcceleratedReceiver) ReceiveFrameStream(offset, length int64, conn io.Reader) (int64, error) {
	if offset < 0 {
		return 0, fmt.Errorf("invalid frame offset: %d", offset)
	}
	if length <= 0 {
		return 0, fmt.Errorf("invalid frame payload length: %d", length)
	}
	// 幂等重发也要消费本次 payload，否则同一连接上的后续帧会失步。
	drain := func() error {
		_, err := io.CopyN(io.Discard, conn, length)
		return err
	}
	return r.receiveFrame(offset, length, drain, func(*os.File) (int64, error) {
		laneFile, err := r.openLaneFile()
		if err != nil {
			return 0, err
		}
		defer laneFile.Close()
		if err := acceleratedReceiverStreamFrame(conn, laneFile, offset, length); err != nil {
			return 0, err
		}
		return length, nil
	})
}

func (r *AcceleratedReceiver) receiveFrame(offset, length int64, drain func() error, write func(store *os.File) (int64, error)) (int64, error) {
	if offset+length > r.totalSize {
		return 0, fmt.Errorf("frame exceeds total size: offset=%d length=%d total=%d", offset, length, r.totalSize)
	}

	r.mu.Lock()
	if r.file == nil || r.finalizing || r.closing {
		r.mu.Unlock()
		return 0, errAcceleratedReceiverClosed
	}
	if completedLength, exists := r.windows[offset]; exists {
		r.mu.Unlock()
		if drain != nil {
			if err := drain(); err != nil {
				return 0, err
			}
		}
		if completedLength != length {
			return 0, fmt.Errorf("frame length mismatch for offset %d: have=%d want=%d", offset, completedLength, length)
		}
		return completedLength, nil
	}
	if r.inFlight[offset] {
		r.mu.Unlock()
		return 0, fmt.Errorf("frame already in progress at offset %d", offset)
	}
	r.inFlight[offset] = true
	store := r.file
	r.mu.Unlock()

	written, err := write(store)

	var onFrameCommitted func(int64)
	r.mu.Lock()
	delete(r.inFlight, offset)
	if len(r.inFlight) == 0 && r.idle != nil {
		r.idle.Broadcast()
	}
	if err == nil {
		if written != length {
			r.mu.Unlock()
			return written, io.ErrShortWrite
		}
		if r.closing {
			r.mu.Unlock()
			return written, errAcceleratedReceiverClosed
		}
		r.windows[offset] = length
		r.bytesWritten += length
		r.markCovered(offset, length)
		onFrameCommitted = r.onFrameCommitted
	}
	r.mu.Unlock()
	if err == nil && onFrameCommitted != nil {
		onFrameCommitted(length)
	}

	return written, err
}

// openLaneFile 为单条数据连接打开独占写句柄：splice 依赖文件当前位置，
// 多连接写同一文件必须各自持句柄，否则 Seek 会互相干扰。
func (r *AcceleratedReceiver) openLaneFile() (*os.File, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.file == nil || r.finalizing || r.closing {
		return nil, errAcceleratedReceiverClosed
	}
	return os.OpenFile(r.tempPath, os.O_WRONLY, 0o600)
}

func (r *AcceleratedReceiver) ServeLane(_ context.Context, _ int, conn net.Conn) error {
	for {
		r.mu.Lock()
		idleTimeout := r.laneIdleTimeout
		r.mu.Unlock()
		if idleTimeout > 0 {
			_ = conn.SetReadDeadline(time.Now().Add(idleTimeout))
		}
		offset, length, err := ReadAcceleratedDataFrameHeader(conn)
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		if idleTimeout > 0 {
			// 空闲上限只约束帧头等待；payload 传输速度由发送端 ACK 超时兜底，
			// 慢链路整帧读取不应被空闲死线误杀。
			_ = conn.SetReadDeadline(time.Time{})
		}
		written, err := r.ReceiveFrameStream(offset, length, conn)
		if err != nil {
			return err
		}
		if err := r.AcknowledgeFrame(offset, written); err != nil {
			return err
		}
		if err := WriteAcceleratedAckFrame(conn, AcceleratedAckFrame{
			Offset: offset,
			Length: written,
		}); err != nil {
			return err
		}
	}
}

func (r *AcceleratedReceiver) BytesReceived() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.bytesWritten
}

func (r *AcceleratedReceiver) Complete(expectedSHA256 string) (string, error) {
	r.mu.Lock()
	if r.file == nil || r.finalizing || r.closing {
		r.mu.Unlock()
		return "", errAcceleratedReceiverClosed
	}
	if len(r.inFlight) > 0 {
		r.mu.Unlock()
		return "", fmt.Errorf("frames still in progress")
	}
	parts := make([]acceleratedWindow, 0, len(r.windows))
	for offset, length := range r.windows {
		parts = append(parts, acceleratedWindow{offset: offset, length: length})
	}
	acked := make(map[int64]int64, len(r.acked))
	for offset, length := range r.acked {
		acked[offset] = length
	}
	coverage := append([]bool(nil), r.coverage...)

	sort.Slice(parts, func(i int, j int) bool {
		return parts[i].offset < parts[j].offset
	})

	nextOffset := int64(0)
	for _, part := range parts {
		if part.offset != nextOffset {
			r.mu.Unlock()
			return "", fmt.Errorf("frame coverage mismatch at offset %d", nextOffset)
		}
		nextOffset += part.length
	}
	if nextOffset != r.totalSize {
		r.mu.Unlock()
		return "", fmt.Errorf("written bytes mismatch: have=%d want=%d", nextOffset, r.totalSize)
	}
	if len(acked) != len(parts) {
		r.mu.Unlock()
		return "", fmt.Errorf("frame ack incomplete: have=%d want=%d", len(acked), len(parts))
	}
	for _, part := range parts {
		ackedLength, ok := acked[part.offset]
		if !ok || ackedLength != part.length {
			r.mu.Unlock()
			return "", fmt.Errorf("frame ack mismatch at offset %d", part.offset)
		}
	}
	for index, covered := range coverage {
		if !covered {
			r.mu.Unlock()
			return "", fmt.Errorf("coverage bitmap incomplete at chunk %d", index)
		}
	}
	r.finalizing = true
	file := r.file
	tempPath := r.tempPath
	r.file = nil
	r.mu.Unlock()

	finalized := false
	defer func() {
		r.mu.Lock()
		r.finalizing = false
		if finalized {
			r.tempPath = ""
		} else {
			r.tempPath = tempPath
		}
		r.mu.Unlock()
	}()

	if expectedSHA256 == "" {
		_ = file.Close()
		return "", fmt.Errorf("file sha256 required")
	}
	if err := acceleratedReceiverSyncFile(file); err != nil {
		_ = file.Close()
		return "", err
	}
	actualHash, err := acceleratedReceiverHashFile(tempPath)
	if err != nil {
		_ = file.Close()
		return "", err
	}
	if actualHash != expectedSHA256 {
		_ = file.Close()
		return "", fmt.Errorf("file sha256 mismatch")
	}
	finalPath, err := commitStagedDownloadFile(file, tempPath, r.dir, r.fileName)
	if err != nil {
		return "", err
	}
	finalized = true
	return finalPath, nil
}

func (r *AcceleratedReceiver) Cleanup() error {
	r.mu.Lock()
	if r.finalizing {
		r.mu.Unlock()
		return errAcceleratedReceiverClosed
	}
	r.closing = true
	for len(r.inFlight) > 0 {
		r.idle.Wait()
	}
	file := r.file
	tempPath := r.tempPath
	r.file = nil
	r.tempPath = ""
	r.closing = false
	r.mu.Unlock()

	if file != nil {
		_ = file.Close()
	}
	if tempPath != "" {
		_ = os.Remove(tempPath)
	}
	return nil
}

func (r *AcceleratedReceiver) AcknowledgeFrame(offset int64, length int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.file == nil || r.finalizing || r.closing {
		return errAcceleratedReceiverClosed
	}
	writtenLength, ok := r.windows[offset]
	if !ok {
		return fmt.Errorf("frame not written at offset %d", offset)
	}
	if writtenLength != length {
		return fmt.Errorf("frame ack length mismatch for offset %d: have=%d want=%d", offset, length, writtenLength)
	}
	r.acked[offset] = length
	return nil
}

func (r *AcceleratedReceiver) markCovered(offset int64, length int64) {
	start := int(offset / r.chunkSize)
	end := int((offset + length - 1) / r.chunkSize)
	if start < 0 {
		start = 0
	}
	if end >= len(r.coverage) {
		end = len(r.coverage) - 1
	}
	for index := start; index <= end; index++ {
		r.coverage[index] = true
	}
}

func acceleratedFileSHA256Hex(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
