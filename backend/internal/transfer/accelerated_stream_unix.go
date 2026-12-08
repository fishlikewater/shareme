//go:build linux || darwin || freebsd

package transfer

import (
	"io"
	"os"
	"syscall"
)

// prepareStreamFile 为 chunk 流式发送提供独占文件句柄：dup 出的句柄共享
// 底层文件但拥有独立偏移，避免并发 chunk 在同一句柄上 Seek 竞争；
// Linux/Darwin 上 TCPConn.ReadFrom 会据此走 sendfile 零拷贝。
func prepareStreamFile(source io.ReaderAt) (*os.File, bool) {
	file, ok := source.(*os.File)
	if !ok {
		return nil, false
	}
	fd, err := syscall.Dup(int(file.Fd()))
	if err != nil {
		return nil, false
	}
	return os.NewFile(uintptr(fd), file.Name()), true
}
