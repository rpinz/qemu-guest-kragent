package qga

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
)

const (
	// DefaultMaxRequestBytes matches upstream QEMU's per-request JSON limit.
	DefaultMaxRequestBytes int64 = 64 << 20
	// DefaultMaxInvalidRequests bounds consecutive malformed or oversized
	// requests in one session before Serve gives up.
	DefaultMaxInvalidRequests = 64
)

// Server runs QGA sessions against a Dispatcher.
type Server struct {
	Dispatcher *Dispatcher
	// MaxRequestBytes bounds one request; zero means DefaultMaxRequestBytes.
	MaxRequestBytes int64
	// MaxInvalidRequests; zero means DefaultMaxInvalidRequests.
	MaxInvalidRequests int
	// Logf logs recoverable errors; nil means log.Printf.
	Logf func(format string, args ...any)
	// Debug logs each request's command name.
	Debug bool
}

func (s *Server) logf(format string, args ...any) {
	if s.Logf != nil {
		s.Logf(format, args...)
		return
	}
	log.Printf(format, args...)
}

// Serve handles requests from r and writes replies to w until reading fails,
// writing fails, or too many consecutive requests are invalid. It returns the
// error that ended the session; io.EOF means r was exhausted.
func (s *Server) Serve(r io.Reader, w io.Writer) error {
	maxRequest := s.MaxRequestBytes
	if maxRequest == 0 {
		maxRequest = DefaultMaxRequestBytes
	}
	maxInvalid := s.MaxInvalidRequests
	if maxInvalid == 0 {
		maxInvalid = DefaultMaxInvalidRequests
	}

	bw := bufio.NewWriter(w)
	var stream io.Reader = &delimitedReader{bufio.NewReader(r)}
	var budget *budgetReader
	var dec *json.Decoder
	resetDecoder := func() {
		budget = &budgetReader{r: stream}
		dec = json.NewDecoder(budget)
	}
	resetDecoder()
	invalid := 0

	for {
		budget.allow = dec.InputOffset() + maxRequest
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			if errors.Is(err, errStreamReset) {
				resetDecoder()
				invalid = 0
				continue
			}
			syntaxErr, isSyntax := errors.AsType[*json.SyntaxError](err)
			tooLarge := errors.Is(err, errRequestTooLarge)
			if !tooLarge && !isSyntax {
				return err
			}
			invalid++
			if invalid > maxInvalid {
				return fmt.Errorf("too many invalid guest command payloads in one session: %w", err)
			}
			s.logf("invalid guest command payload: %v", err)
			if err := writeError(bw, err, nil); err != nil {
				return err
			}
			if tooLarge {
				// Everything the decoder buffered belongs to the oversized request.
				stream, err = recoverMessageStream(bytes.NewReader(nil), stream, 0)
			} else {
				stream, err = recoverMessageStream(dec.Buffered(), stream, syntaxErr.Offset-dec.InputOffset())
			}
			if err != nil {
				return err
			}
			resetDecoder()
			continue
		}
		invalid = 0
		msg, err := DecodeMessage(raw)
		if err != nil {
			if err := writeError(bw, err, msg.ID); err != nil {
				return err
			}
			continue
		}
		if s.Debug {
			s.logf("request: %s", msg.Execute)
		}
		if err := s.Dispatcher.Handle(msg, bw); err != nil {
			s.logf("command %q failed: %v", msg.Execute, err)
			// Discard the incomplete reply and clear the writer's sticky error.
			bw.Reset(w)
		}
	}
}
