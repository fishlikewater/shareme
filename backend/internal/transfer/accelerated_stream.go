package transfer

import (
	"io"
	"net"
	"os"
)

// streamFileRangeToConn writes file[offset:offset+length] to conn. The file
// handle must be owned by the caller (its position is moved). TCP connections
// use ReadFrom, so Linux/Darwin send the bytes with sendfile (zero copy).
func streamFileRangeToConn(conn net.Conn, file *os.File, offset, length int64) error {
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return err
	}
	source := io.LimitReader(file, length)
	var written int64
	var err error
	if readerFrom, ok := conn.(io.ReaderFrom); ok {
		written, err = readerFrom.ReadFrom(source)
	} else {
		written, err = io.Copy(conn, source)
	}
	if err != nil {
		return err
	}
	if written != length {
		return io.ErrShortWrite
	}
	return nil
}

// streamConnToFileRange reads exactly length bytes from conn into
// file[offset:offset+length]. The file handle must be owned by the caller and
// seekable; on Linux (*os.File).ReadFrom moves socket bytes with splice
// (zero copy), elsewhere it falls back to buffered copies.
func streamConnToFileRange(conn io.Reader, file *os.File, offset, length int64) error {
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return err
	}
	source := io.LimitReader(conn, length)
	written, err := file.ReadFrom(source)
	if err != nil {
		return err
	}
	if written != length {
		return io.ErrUnexpectedEOF
	}
	return nil
}
