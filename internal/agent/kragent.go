// Package agent implements qemu-guest-kragent, a minimal QEMU Guest Agent for
// gokrazy.
package agent

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

var debug = flag.Bool("debug", false, "print debug messages")
var guestSleep = time.Sleep
var guestOpenFile = os.OpenFile
var guestFindAgentDevice = findGuestAgentDevice
var guestReadAgentReader = readAgentCharDevice
var guestDeviceWalk = filepath.Walk
var guestDeviceReadFile = os.ReadFile
var guestDeviceSysRoot = "/sys/devices"
var guestSetNonblock = unix.SetNonblock
var guestEpollCreate1 = unix.EpollCreate1
var guestEpollCtl = unix.EpollCtl
var guestEpollWait = unix.EpollWait
var guestUnixRead = unix.Read
var guestUnixClose = unix.Close
var guestRunAgent = runAgent
var guestFatal = log.Fatal
var guestFindDeviceRetryDelay = 5 * time.Second
var guestRetrySessionErrors = true

const maxRecoverableDecodeErrorsPerSession = 64
const syncDelimiter byte = 0xff

var errStreamReset = errors.New("guest agent stream reset")
var errRequestTooLarge = errors.New("request exceeds the guest agent size limit")

// Matches upstream QEMU's per-request JSON token size limit.
var maxRequestBytes int64 = 64 << 20

// Main parses flags and runs the agent until it fails fatally.
func Main() {
	flag.Parse()
	if err := guestRunAgent(); err != nil {
		guestFatal(err)
	}
}

func runAgent() error {
	log.Printf("qemu-guest-kragent starting")

	state := &agentState{
		freezeStatus: guestFsfreezeStatusThawed,
		execs:        newExecRegistry(),
		files:        newFileRegistry(),
	}
	defer state.files.closeAll()

	for {
		dev := waitForAgentDevice()
		log.Printf("found guest agent device at %v", dev)
		if err := runAgentSession(dev, state); err != nil {
			log.Printf("guest agent session error: %v", err)
			if !guestRetrySessionErrors {
				return err
			}
			guestSleep(guestFindDeviceRetryDelay)
		}
	}
}

func waitForAgentDevice() string {
	for {
		dev, err := guestFindAgentDevice()
		if err == nil {
			return dev
		}
		log.Printf("error finding guest agent device: %v", err)
		log.Printf("retrying device discovery in %s", guestFindDeviceRetryDelay)
		guestSleep(guestFindDeviceRetryDelay)
	}
}

func runAgentSession(dev string, state *agentState) error {
	pf, err := guestOpenFile(dev, os.O_RDWR, 0o666)
	if err != nil {
		return err
	}
	defer func() { _ = pf.Close() }()

	bw := bufio.NewWriter(pf)
	var stream io.Reader = &delimitedReader{bufio.NewReader(guestReadAgentReader(int(pf.Fd())))}
	var budget *budgetReader
	var dec *json.Decoder
	resetDecoder := func() {
		budget = &budgetReader{r: stream}
		dec = json.NewDecoder(budget)
	}
	resetDecoder()
	recoverableDecodeErrors := 0

	for {
		budget.allow = dec.InputOffset() + maxRequestBytes
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			if errors.Is(err, errStreamReset) {
				resetDecoder()
				recoverableDecodeErrors = 0
				continue
			}
			var syntaxErr *json.SyntaxError
			tooLarge := errors.Is(err, errRequestTooLarge)
			if !tooLarge && !errors.As(err, &syntaxErr) {
				return err
			}
			recoverableDecodeErrors++
			if recoverableDecodeErrors > maxRecoverableDecodeErrorsPerSession {
				return fmt.Errorf("too many invalid guest command payloads in one session: %w", err)
			}
			log.Printf("invalid guest command payload: %v", err)
			if err := writeResponse(bw, errorEnvelope{
				Err: qgaError{Class: "GenericError", Desc: err.Error()},
			}, false); err != nil {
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
		recoverableDecodeErrors = 0
		msg, err := decodeMessage(raw)
		if err != nil {
			if err := writeResponse(bw, errorEnvelope{
				Err: qgaError{Class: "GenericError", Desc: err.Error()},
				ID:  msg.ID,
			}, false); err != nil {
				return err
			}
			continue
		}
		if *debug {
			log.Printf("request: %s", msg.Execute)
		}
		if err := handleMessage(msg, state, bw); err != nil {
			log.Printf("command %q failed: %v", msg.Execute, err)
		}
	}
}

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
	switch i := bytes.IndexByte(chunk, syncDelimiter); {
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

type agentState struct {
	freezeStatus string
	execs        *execRegistry
	files        *fileRegistry
}

type message struct {
	Execute   string          `json:"execute,omitempty"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
	ID        json.RawMessage `json:"id,omitempty"`
}

type returnEnvelope struct {
	Val any             `json:"return"`
	ID  json.RawMessage `json:"id,omitempty"`
}

type errorEnvelope struct {
	Err qgaError        `json:"error"`
	ID  json.RawMessage `json:"id,omitempty"`
}

type qgaError struct {
	Class string `json:"class"`
	Desc  string `json:"desc"`
}

func findGuestAgentDevice() (string, error) {
	var devName string
	err := guestDeviceWalk(guestDeviceSysRoot, func(path string, fi fs.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !fi.Mode().IsRegular() || !strings.Contains(path, "/virtio-ports/vport") || !strings.HasSuffix(path, "/name") {
			return nil
		}
		name, err := guestDeviceReadFile(path)
		if err != nil {
			return err
		}
		if string(bytes.TrimSpace(name)) != "org.qemu.guest_agent.0" {
			return nil
		}
		devName = "/dev/" + filepath.Base(filepath.Dir(path))
		return nil
	})
	if devName != "" {
		return devName, nil
	}
	if err == nil {
		err = errors.New("no QEMU guest agent virtio-serial socket found")
	}
	return "", err
}

func readAgentCharDevice(fd int) io.Reader {
	if err := guestSetNonblock(fd, false); err != nil {
		pr, pw := io.Pipe()
		_ = pw.CloseWithError(err)
		return pr
	}

	pr, pw := io.Pipe()
	go func() {
		epfd, err := guestEpollCreate1(0)
		if err != nil {
			_ = pw.CloseWithError(fmt.Errorf("EpollCreate1: %w", err))
			return
		}
		closeEpfd := guestUnixClose
		defer func() { _ = closeEpfd(epfd) }()

		// Note that it's important to use edge-triggered epoll here. When the
		// hypervisor host side of the virtio-serial is not present (or not
		// reading?), the epoll readability of our file descriptor is 17:
		// EPOLLIN & EPOLLHUP. With level-triggered epoll, we'd spin forever
		// because HUP means it's always readable. What we used to do (and the
		// official qemu-guest-agent seems to still do as of 2023-04-03) is just
		// spin but with a sleep in the middle. So it's the worst of both
		// worlds: you're still wasting CPU (but more slowly), and you now also
		// have latency from qemu agent queries from the host since you're stuck
		// in a sleep most the time, not blocking in an epoll_wait where we want
		// to be.  With this way, we block in epoll_wait, get a epoll_wait
		// event with "Events: 1" (readable) on our fd, then read it to exhaustion,
		// epoll_wait again, get "Events: 17" (readable + hup), read again,
		// get nothing (0, nil), and go back into epoll_wait. Here edge triggered
		// saves the day: it blocks until we change from IN|HUP to something else,
		// usually back to just readable (without HUP) and we continue.
		epollFd, err := toInt32(fd)
		if err != nil {
			_ = pw.CloseWithError(fmt.Errorf("EpollCtl: fd %w", err))
			return
		}
		evt := unix.EpollEvent{
			Events: unix.EPOLLIN | unix.EPOLLET,
			Fd:     epollFd,
		}
		if err := guestEpollCtl(epfd, unix.EPOLL_CTL_ADD, fd, &evt); err != nil {
			_ = pw.CloseWithError(fmt.Errorf("EpollCtl: %w", err))
			return
		}

		events := make([]unix.EpollEvent, 1)
		buf := make([]byte, 1024)
		for {
			n, err := guestEpollWait(epfd, events, -1)
			if err != nil {
				if errors.Is(err, syscall.EINTR) {
					continue
				}
				_ = pw.CloseWithError(fmt.Errorf("EpollWait: %w", err))
				return
			}
			if n == 0 {
				continue
			}
			for {
				n, err := guestUnixRead(fd, buf)
				if n > 0 {
					if _, err := pw.Write(buf[:n]); err != nil {
						_ = pw.CloseWithError(fmt.Errorf("pipe write: %w", err))
						return
					}
					continue
				}
				if err != nil {
					if errors.Is(err, syscall.EINTR) {
						continue
					}
					if errors.Is(err, syscall.EAGAIN) {
						break
					}
					_ = pw.CloseWithError(fmt.Errorf("Read: %w", err))
					return
				}
				if n == 0 {
					break
				}
				break
			}
		}
	}()
	return pr
}
