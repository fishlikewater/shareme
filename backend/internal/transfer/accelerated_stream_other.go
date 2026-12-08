//go:build !linux && !darwin && !freebsd

package transfer

import (
	"io"
	"os"
)

// prepareStreamFile 在没有 sendfile 的平台返回 false，发送端回退为
// SectionReader 流式拷贝（仍是流式写出，不经过内核零拷贝路径）。
func prepareStreamFile(io.ReaderAt) (*os.File, bool) {
	return nil, false
}
