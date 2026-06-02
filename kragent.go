// qemu-guest-kragent is a minimal QEMU Guest Agent implementation for gokrazy.
package main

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

func main() {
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
	}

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
	defer pf.Close()

	bw := bufio.NewWriter(pf)
	enc := json.NewEncoder(bw)
	stream := guestReadAgentReader(int(pf.Fd()))
	dec := json.NewDecoder(stream)
	recoverableDecodeErrors := 0

	for {
		var msg message
		if err := dec.Decode(&msg); err != nil {
			if !shouldRecoverDecodeError(err) {
				return err
			}
			recoverableDecodeErrors++
			if recoverableDecodeErrors > maxRecoverableDecodeErrorsPerSession {
				return fmt.Errorf("too many invalid guest command payloads in one session: %w", err)
			}
			log.Printf("invalid guest command payload: %v", err)
			stream, err = recoverMessageStream(dec, stream)
			if err != nil {
				return err
			}
			dec = json.NewDecoder(stream)
			continue
		}
		recoverableDecodeErrors = 0
		if *debug {
			log.Printf("request: %s", msg.Execute)
		}
		if err := handleMessage(msg, state, bw, enc); err != nil {
			log.Printf("command %q failed: %v", msg.Execute, err)
		}
	}
}

func shouldRecoverDecodeError(err error) bool {
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	return errors.As(err, &syntaxErr) || errors.As(err, &typeErr)
}

func recoverMessageStream(dec *json.Decoder, stream io.Reader) (io.Reader, error) {
	return skipToNextMessage(io.MultiReader(dec.Buffered(), stream))
}

func skipToNextMessage(stream io.Reader) (io.Reader, error) {
	br := bufio.NewReader(stream)
	atStart := true
	for {
		b, err := br.ReadByte()
		if err != nil {
			return nil, err
		}
		if atStart {
			switch b {
			case ' ', '\n', '\t', '\r':
				continue
			case '{':
				// Drop the opening brace of the malformed payload so recovery
				// advances to the next message start instead of looping.
				atStart = false
				continue
			}
			atStart = false
		}
		if b != '{' {
			continue
		}
		if err := br.UnreadByte(); err != nil {
			return nil, err
		}
		return br, nil
	}
}

type agentState struct {
	freezeStatus string
	execs        *execRegistry
}

type message struct {
	Execute   string          `json:"execute,omitempty"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
}

type returnEnvelope struct {
	Val any `json:"return"`
}

type errorEnvelope struct {
	Err qgaError `json:"error"`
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
		defer guestUnixClose(epfd)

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
		evt := unix.EpollEvent{
			Events: unix.EPOLLIN | unix.EPOLLET,
			Fd:     int32(fd),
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
