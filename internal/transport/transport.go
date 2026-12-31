package transport

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// PortName is the virtio-serial port name QEMU uses for the guest agent.
const PortName = "org.qemu.guest_agent.0"

// ErrNoDevice means no virtio-serial port named PortName exists.
var ErrNoDevice = errors.New("no QEMU guest agent virtio-serial socket found")

// Env holds the system calls the transport uses.
type Env struct {
	// SysRoot is searched for virtio-ports/vport*/name files.
	SysRoot      string
	Walk         func(root string, fn filepath.WalkFunc) error
	ReadFile     func(name string) ([]byte, error)
	OpenFile     func(name string, flag int, perm os.FileMode) (*os.File, error)
	SetNonblock  func(fd int, nonblocking bool) error
	EpollCreate1 func(flag int) (int, error)
	EpollCtl     func(epfd, op, fd int, event *unix.EpollEvent) error
	EpollWait    func(epfd int, events []unix.EpollEvent, msec int) (int, error)
	Read         func(fd int, p []byte) (int, error)
	Close        func(fd int) error
}

// DefaultEnv uses the real system.
func DefaultEnv() Env {
	return Env{
		SysRoot:      "/sys/devices",
		Walk:         filepath.Walk,
		ReadFile:     os.ReadFile,
		OpenFile:     os.OpenFile,
		SetNonblock:  unix.SetNonblock,
		EpollCreate1: unix.EpollCreate1,
		EpollCtl:     unix.EpollCtl,
		EpollWait:    unix.EpollWait,
		Read:         unix.Read,
		Close:        unix.Close,
	}
}

// FindDevice returns the /dev path of the guest agent port.
func (e Env) FindDevice() (string, error) {
	var devName string
	err := e.Walk(e.SysRoot, func(path string, fi fs.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !fi.Mode().IsRegular() || !strings.Contains(path, "/virtio-ports/vport") || !strings.HasSuffix(path, "/name") {
			return nil
		}
		name, err := e.ReadFile(path)
		if err != nil {
			return err
		}
		if string(bytes.TrimSpace(name)) != PortName {
			return nil
		}
		devName = "/dev/" + filepath.Base(filepath.Dir(path))
		return nil
	})
	if devName != "" {
		return devName, nil
	}
	if err == nil {
		err = ErrNoDevice
	}
	return "", err
}

// Device is an open guest agent port.
type Device struct {
	f *os.File
	r *io.PipeReader
}

// Open opens the port at path for reading and writing.
func (e Env) Open(path string) (*Device, error) {
	f, err := e.OpenFile(path, os.O_RDWR, 0o666)
	if err != nil {
		return nil, err
	}
	return &Device{f: f, r: e.reader(int(f.Fd()))}, nil
}

func (d *Device) Read(p []byte) (int, error)  { return d.r.Read(p) }
func (d *Device) Write(p []byte) (int, error) { return d.f.Write(p) }
func (d *Device) Close() error {
	_ = d.r.Close()
	return d.f.Close()
}

// reader streams fd through edge-triggered epoll.
//
// Edge triggering matters: when the host side of the virtio-serial port is
// absent (or not reading), the fd reports EPOLLIN|EPOLLHUP permanently, so a
// level-triggered loop would spin. The reference agent spins with a sleep,
// which wastes CPU and delays replies. Here we block in epoll_wait, read to
// exhaustion on each edge (a HUP read returns 0 bytes), and block again until
// the state changes, usually back to plain readable.
func (e Env) reader(fd int) *io.PipeReader {
	pr, pw := io.Pipe()
	if err := e.SetNonblock(fd, false); err != nil {
		_ = pw.CloseWithError(err)
		return pr
	}
	go e.pump(fd, pw)
	return pr
}

func (e Env) pump(fd int, pw *io.PipeWriter) {
	epfd, err := e.EpollCreate1(0)
	if err != nil {
		_ = pw.CloseWithError(fmt.Errorf("EpollCreate1: %w", err))
		return
	}
	defer func() { _ = e.Close(epfd) }()

	if fd < math.MinInt32 || fd > math.MaxInt32 {
		_ = pw.CloseWithError(fmt.Errorf("EpollCtl: fd %d overflows int32", fd))
		return
	}
	evt := unix.EpollEvent{Events: unix.EPOLLIN | unix.EPOLLET, Fd: int32(fd)}
	if err := e.EpollCtl(epfd, unix.EPOLL_CTL_ADD, fd, &evt); err != nil {
		_ = pw.CloseWithError(fmt.Errorf("EpollCtl: %w", err))
		return
	}

	events := make([]unix.EpollEvent, 1)
	buf := make([]byte, 1024)
	for {
		n, err := e.EpollWait(epfd, events, -1)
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
		if err := e.drain(fd, buf, pw); err != nil {
			_ = pw.CloseWithError(err)
			return
		}
	}
}

// drain reads fd until it would block or reports end of data.
func (e Env) drain(fd int, buf []byte, pw *io.PipeWriter) error {
	for {
		n, err := e.Read(fd, buf)
		if n > 0 {
			if _, err := pw.Write(buf[:n]); err != nil {
				return fmt.Errorf("pipe write: %w", err)
			}
			continue
		}
		switch {
		case err == nil, errors.Is(err, syscall.EAGAIN):
			return nil
		case errors.Is(err, syscall.EINTR):
			continue
		default:
			return fmt.Errorf("Read: %w", err)
		}
	}
}
