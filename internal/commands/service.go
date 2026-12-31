package commands

import (
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/umegbewe/go-utmp"
	"golang.org/x/sys/unix"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

// Paths are the kernel and system files the commands read or write.
type Paths struct {
	Mounts           string // fsfreeze, fsinfo, fstrim
	ProcStat         string
	ProcDiskstats    string
	ProcLoadavg      string
	ProcNetRoute     string
	ProcNetIPv6Route string
	SysBlock         string
	SysDevBlock      string
	OSRelease        string
	PowerState       string
	PowerDisk        string
	Utmp             []string // tried in order
}

// Env holds every system interaction the commands perform. Tests replace
// fields with fakes; DefaultEnv uses the real system.
type Env struct {
	Paths Paths

	ReadFile     func(name string) ([]byte, error)
	ReadDir      func(name string) ([]os.DirEntry, error)
	WriteFile    func(path, value string) error // sysfs writes; no create or truncate
	Open         func(name string) (*os.File, error)
	CloseFile    func(f *os.File) error
	Readlink     func(name string) (string, error)
	EvalSymlinks func(name string) (string, error)
	Stat         func(path string, st *unix.Stat_t) error
	Statfs       func(path string, st *unix.Statfs_t) error

	// FreezeIoctl issues FIFREEZE or FITHAW on fd.
	FreezeIoctl func(fd, request uintptr) error
	// FstrimIoctl issues FITRIM on fd.
	FstrimIoctl func(fd uintptr, r *fstrimRange) unix.Errno

	Now          func() time.Time
	Settimeofday func(tv *unix.Timeval) error
	// ReadRTC returns the hardware clock as Unix nanoseconds.
	ReadRTC  func() (int64, error)
	WriteRTC func(t time.Time) error

	Hostname       func() (string, error)
	Uname          func(buf *unix.Utsname) error
	ReadUtmp       func(path string) ([]utmp.Record, error)
	Interfaces     func() ([]net.Interface, error)
	InterfaceAddrs func(iface net.Interface) ([]net.Addr, error)

	Reboot func(cmd int) error
}

// DefaultEnv uses the real system.
func DefaultEnv() Env {
	return Env{
		Paths: Paths{
			Mounts:           "/proc/self/mountinfo",
			ProcStat:         "/proc/stat",
			ProcDiskstats:    "/proc/diskstats",
			ProcLoadavg:      "/proc/loadavg",
			ProcNetRoute:     "/proc/net/route",
			ProcNetIPv6Route: "/proc/net/ipv6_route",
			SysBlock:         "/sys/block",
			SysDevBlock:      "/sys/dev/block",
			OSRelease:        "/etc/os-release",
			PowerState:       "/sys/power/state",
			PowerDisk:        "/sys/power/disk",
			Utmp:             []string{"/run/utmp", "/var/run/utmp"},
		},
		ReadFile:       os.ReadFile,
		ReadDir:        os.ReadDir,
		WriteFile:      writeSysfs,
		Open:           os.Open,
		CloseFile:      func(f *os.File) error { return f.Close() },
		Readlink:       os.Readlink,
		EvalSymlinks:   filepath.EvalSymlinks,
		Stat:           unix.Stat,
		Statfs:         unix.Statfs,
		FreezeIoctl:    ioctl,
		FstrimIoctl:    fstrimIoctl,
		Now:            time.Now,
		Settimeofday:   unix.Settimeofday,
		ReadRTC:        readHardwareClock,
		WriteRTC:       writeHardwareClock,
		Hostname:       os.Hostname,
		Uname:          unix.Uname,
		ReadUtmp:       func(path string) ([]utmp.Record, error) { return utmp.ReadFile(path) },
		Interfaces:     net.Interfaces,
		InterfaceAddrs: interfaceAddrs,
		Reboot:         unix.Reboot,
	}
}

// Config holds values that are not system interactions.
type Config struct {
	// Version is reported by guest-info.
	Version string
	// MaxRequestBytes bounds guest-file-write payloads; zero means
	// qga.DefaultMaxRequestBytes. Keep it equal to the qga.Server limit.
	MaxRequestBytes int64
}

// Service implements the QGA commands and owns their state: running and
// finished guest-exec processes, open guest-file handles, and the freeze state.
// Its handlers run on the session goroutine, one at a time.
type Service struct {
	env          Env
	cfg          Config
	execs        *execRegistry
	files        *fileRegistry
	freezeStatus string
}

// New returns a Service with nothing frozen and no open handles.
func New(env Env, cfg Config) *Service {
	if cfg.MaxRequestBytes == 0 {
		cfg.MaxRequestBytes = qga.DefaultMaxRequestBytes
	}
	s := &Service{
		env:          env,
		cfg:          cfg,
		execs:        newExecRegistry(),
		files:        newFileRegistry(),
		freezeStatus: guestFsfreezeStatusThawed,
	}
	return s
}

// Frozen reports whether guest-fsfreeze-freeze froze filesystems that have not
// been thawed.
func (s *Service) Frozen() bool { return s.freezeStatus == guestFsfreezeStatusFrozen }

// Close closes all open guest-file handles.
func (s *Service) Close() { s.files.closeAll() }
