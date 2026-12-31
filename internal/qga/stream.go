package qga

import (
	"bufio"
	"bytes"
	"errors"
	"io"
)

var (
	errStreamReset     = errors.New("guest agent stream reset")
	errRequestTooLarge = errors.New("request exceeds the guest agent size limit")
)

// budgetReader stops delivering input once the request being decoded reaches
// its byte budget, so a single oversized request cannot be buffered unbounded.
type budgetReader struct {
	r        io.Reader
	n, allow int64
}

func (b *budgetReader) Read(p []byte) (int, error) {
	remaining := b.allow - b.n
	if remaining <= 0 {
		return 0, errRequestTooLarge
	}
	if int64(len(p)) > remaining {
		p = p[:remaining]
	}
	n, err := b.r.Read(p)
	b.n += int64(n)
	return n, err
}

type delimitedReader struct {
	reader *bufio.Reader
}

// Surface a sentinel as a read boundary even when it interrupts a JSON token.
func (r *delimitedReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if _, err := r.reader.Peek(1); err != nil {
		return 0, err
	}
	chunk, _ := r.reader.Peek(min(len(p), r.reader.Buffered()))
	switch i := bytes.IndexByte(chunk, SyncDelimiter); {
	case i == 0:
		_, _ = r.reader.Discard(1)
		return 0, errStreamReset
	case i > 0:
		chunk = chunk[:i]
	}
	n := copy(p, chunk)
	_, _ = r.reader.Discard(n)
	return n, nil
}

func recoverMessageStream(buffered, stream io.Reader, offset int64) (io.Reader, error) {
	// Do not dispatch nested objects from inside a malformed request.
	_, _ = io.CopyN(io.Discard, buffered, max(offset-1, 0))
	tail, _ := io.ReadAll(buffered)
	if _, after, ok := bytes.Cut(tail, []byte{'\n'}); ok {
		return io.MultiReader(bytes.NewReader(after), stream), nil
	}
	var b [1]byte
	for {
		_, err := io.ReadFull(stream, b[:])
		if errors.Is(err, errStreamReset) {
			return stream, nil
		}
		if err != nil {
			return nil, err
		}
		if b[0] == '\n' {
			return stream, nil
		}
	}
}
