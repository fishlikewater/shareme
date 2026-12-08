package transfer

import (
	"context"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"shareme/backend/internal/protocol"
)

// acceleratedPipelineDepth 是每条 lane 连接允许的未确认帧上限。
const acceleratedPipelineDepth = 2

type acceleratedPipelineTask struct {
	offset   int64
	length   int64
	attempts int
}

type acceleratedPipelineLaneResult struct {
	failed []acceleratedPipelineTask
	fatal  error
}

// sendStreaming 通过持久 lane 连接发送全部分片：每条 lane 只建链一次，同一
// 连接上最多保留若干未确认帧（流水）；lane 故障时其未确认与未发出的分片
// 进入下一波重试。
func (s *AcceleratedSender) sendStreaming(
	ctx context.Context,
	source io.ReaderAt,
	prepare protocol.AcceleratedPrepareResponse,
	chunkSize int64,
	ackTimeout time.Duration,
	controller *AcceleratedStripingController,
	totalSize int64,
) error {
	remaining := make([]acceleratedPipelineTask, 0, int((totalSize+chunkSize-1)/chunkSize))
	for offset := int64(0); offset < totalSize; offset += chunkSize {
		length := chunkSize
		if remainder := totalSize - offset; remainder < length {
			length = remainder
		}
		remaining = append(remaining, acceleratedPipelineTask{offset: offset, length: length})
	}

	backoff := acceleratedChunkRetryBackoff
	for wave := 0; len(remaining) > 0; wave++ {
		if wave > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
			}
			backoff *= 2
		}
		lanes := controller.Current()
		if lanes <= 0 {
			lanes = 1
		}
		if lanes > len(remaining) {
			lanes = len(remaining)
		}
		depth := pipelineDepthFor(prepare, chunkSize, lanes)
		startedAt := time.Now()
		committed, failed, blocked, fatal := s.runStreamingWave(ctx, source, prepare, ackTimeout, lanes, depth, remaining)
		if fatal != nil {
			return fatal
		}
		controller.Observe(AcceleratedStripingWindow{
			BytesTransferred: committed,
			Duration:         time.Since(startedAt),
			SenderBlocked:    blocked,
		})
		next := make([]acceleratedPipelineTask, 0, len(failed))
		for _, task := range failed {
			task.attempts++
			if task.attempts > acceleratedChunkMaxRetries {
				return &AcceleratedSendError{
					Phase: AcceleratedSendPhaseStream,
					Err:   fmt.Errorf("chunk offset %d retry exhausted after %d attempts", task.offset, task.attempts),
				}
			}
			next = append(next, task)
		}
		remaining = next
	}
	return nil
}

// pipelineDepthFor 依据协商的在途字节窗口决定每 lane 的流水深度。
func pipelineDepthFor(prepare protocol.AcceleratedPrepareResponse, chunkSize int64, lanes int) int {
	if prepare.MaxInFlightBytes <= 0 || chunkSize <= 0 || lanes <= 0 {
		return 1
	}
	depth := int(prepare.MaxInFlightBytes / (chunkSize * int64(lanes)))
	if depth < 1 {
		return 1
	}
	if depth > acceleratedPipelineDepth {
		return acceleratedPipelineDepth
	}
	return depth
}

func (s *AcceleratedSender) runStreamingWave(
	ctx context.Context,
	source io.ReaderAt,
	prepare protocol.AcceleratedPrepareResponse,
	ackTimeout time.Duration,
	lanes int,
	depth int,
	tasks []acceleratedPipelineTask,
) (committed int64, failed []acceleratedPipelineTask, senderBlocked bool, fatal error) {
	taskCh := make(chan acceleratedPipelineTask)
	unsentCh := make(chan []acceleratedPipelineTask, 1)
	var committedBytes atomic.Int64
	var blocked atomic.Bool

	go func() {
		defer close(taskCh)
		for index, task := range tasks {
			select {
			case <-ctx.Done():
				unsentCh <- tasks[index:]
				return
			case taskCh <- task:
			}
		}
		unsentCh <- nil
	}()

	results := make(chan acceleratedPipelineLaneResult, lanes)
	var wg sync.WaitGroup
	for laneIndex := 0; laneIndex < lanes; laneIndex++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			results <- s.runPipelineLane(ctx, source, prepare, index, ackTimeout, depth, taskCh, &committedBytes, &blocked)
		}(laneIndex)
	}
	wg.Wait()
	close(results)

	var drained []acceleratedPipelineTask
	for task := range taskCh {
		drained = append(drained, task)
	}
	unsent := <-unsentCh

	for result := range results {
		if result.fatal != nil && fatal == nil {
			fatal = result.fatal
		}
		failed = append(failed, result.failed...)
	}
	failed = append(failed, drained...)
	failed = append(failed, unsent...)
	return committedBytes.Load(), failed, blocked.Load(), fatal
}

func (s *AcceleratedSender) runPipelineLane(
	ctx context.Context,
	source io.ReaderAt,
	prepare protocol.AcceleratedPrepareResponse,
	laneIndex int,
	ackTimeout time.Duration,
	depth int,
	taskCh <-chan acceleratedPipelineTask,
	committed *atomic.Int64,
	blocked *atomic.Bool,
) acceleratedPipelineLaneResult {
	conn, err := s.dialLane(ctx, laneIndex, prepare)
	if err != nil {
		if ctx.Err() != nil {
			return acceleratedPipelineLaneResult{fatal: ctx.Err()}
		}
		return acceleratedPipelineLaneResult{}
	}
	defer conn.Close()

	if err := WriteAcceleratedHello(conn, AcceleratedHelloFrame{
		SessionID:     prepare.SessionID,
		TransferToken: prepare.TransferToken,
		LaneIndex:     laneIndex,
	}); err != nil {
		if ctx.Err() != nil {
			return acceleratedPipelineLaneResult{fatal: ctx.Err()}
		}
		return acceleratedPipelineLaneResult{}
	}

	var mu sync.Mutex
	cond := sync.NewCond(&mu)
	expectations := make([]acceleratedPipelineTask, 0, depth)
	var laneErr error

	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		for {
			if ackTimeout > 0 {
				_ = conn.SetReadDeadline(time.Now().Add(ackTimeout))
			}
			ack, err := ReadAcceleratedAckFrame(conn)
			mu.Lock()
			if err != nil {
				if laneErr == nil {
					laneErr = err
				}
				cond.Broadcast()
				mu.Unlock()
				return
			}
			if len(expectations) == 0 {
				if laneErr == nil {
					laneErr = fmt.Errorf("unexpected receiver ack: offset=%d length=%d", ack.Offset, ack.Length)
				}
				cond.Broadcast()
				mu.Unlock()
				return
			}
			head := expectations[0]
			expectations = expectations[1:]
			if ack.Offset != head.offset || ack.Length != head.length {
				if laneErr == nil {
					laneErr = fmt.Errorf("receiver ack mismatch: offset=%d length=%d", ack.Offset, ack.Length)
				}
			} else {
				committed.Add(head.length)
				if s.onChunkCommitted != nil {
					s.onChunkCommitted(head.length)
				}
			}
			cond.Broadcast()
			mu.Unlock()
			if laneErr != nil {
				return
			}
		}
	}()

	writeChunk := func(task acceleratedPipelineTask) error {
		if err := WriteAcceleratedDataFrameHeader(conn, task.offset, task.length); err != nil {
			return err
		}
		if laneFile, ok := prepareStreamFile(source); ok {
			defer laneFile.Close()
			return streamFileRangeToConn(conn, laneFile, task.offset, task.length)
		}
		_, err := io.Copy(conn, io.NewSectionReader(source, task.offset, task.length))
		return err
	}

	var failed []acceleratedPipelineTask
	for {
		mu.Lock()
		for laneErr == nil && len(expectations) >= depth {
			cond.Wait()
		}
		laneHealthy := laneErr == nil
		mu.Unlock()
		if !laneHealthy || ctx.Err() != nil {
			break
		}

		var task acceleratedPipelineTask
		var ok bool
		select {
		case <-ctx.Done():
		case task, ok = <-taskCh:
		}
		if !ok {
			break
		}

		// 先登记期望再写帧：接收端可能在本 goroutine 入队前就回 ACK。
		mu.Lock()
		if laneErr != nil {
			mu.Unlock()
			failed = append(failed, task)
			break
		}
		expectations = append(expectations, task)
		mu.Unlock()

		chunkStartedAt := time.Now()
		if err := writeChunk(task); err != nil {
			mu.Lock()
			// 写失败的分片不会收到 ACK：撤回刚登记的期望，避免误配下一条 ACK。
			if len(expectations) > 0 && expectations[len(expectations)-1] == task {
				expectations = expectations[:len(expectations)-1]
			}
			if laneErr == nil {
				laneErr = err
			}
			cond.Broadcast()
			mu.Unlock()
			failed = append(failed, task)
			break
		}
		if time.Since(chunkStartedAt) >= acceleratedSenderBlockedThreshold {
			blocked.Store(true)
		}
	}

	mu.Lock()
	for laneErr == nil && len(expectations) > 0 {
		cond.Wait()
	}
	for _, pending := range expectations {
		failed = append(failed, pending)
	}
	expectations = nil
	mu.Unlock()

	_ = conn.Close()
	<-readerDone

	if ctx.Err() != nil {
		return acceleratedPipelineLaneResult{failed: failed, fatal: ctx.Err()}
	}
	return acceleratedPipelineLaneResult{failed: failed}
}
