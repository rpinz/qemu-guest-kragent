package commands

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestReadOSRelease(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "os-release")
	err := os.WriteFile(path, []byte(`NAME="BeanOS"
ID=beanos
PRETTY_NAME="BeanOS 1.2"
VERSION_ID=1.2
`), 0o644)
	if err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	values, err := readOSRelease(path)
	if err != nil {
		t.Fatalf("readOSRelease: %v", err)
	}
	if got, want := values["NAME"], "BeanOS"; got != want {
		t.Fatalf("NAME = %q, want %q", got, want)
	}
	if got, want := values["PRETTY_NAME"], "BeanOS 1.2"; got != want {
		t.Fatalf("PRETTY_NAME = %q, want %q", got, want)
	}
}

func TestHandleGuestGetOSInfo(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	writeTestFile(t, s.env.Paths.OSRelease, "NAME=\"BeanOS\"\nID=beanos\n")

	result, err := s.handleGuestGetOSInfo(nil)
	if err != nil {
		t.Fatalf("handleGuestGetOSInfo: %v", err)
	}
	info, ok := result.Response.(guestOSInfo)
	if !ok {
		t.Fatalf("response type = %T, want guestOSInfo", result.Response)
	}
	if info.Name != "BeanOS" || info.ID != "beanos" {
		t.Fatalf("osinfo = %#v, want BeanOS", info)
	}
}

func TestGetOSInfoFallbackAndUnameError(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)

	s.env.Uname = func(uts *unix.Utsname) error {
		copy(uts.Release[:], []byte("6.1.0"))
		copy(uts.Version[:], []byte("vtest"))
		copy(uts.Machine[:], []byte("x86_64"))
		return nil
	}
	info, err := s.getOSInfo()
	if err != nil {
		t.Fatalf("getOSInfo fallback: %v", err)
	}
	if info.Name != "Linux" || info.ID == "" {
		t.Fatalf("fallback info = %#v, want linux defaults", info)
	}

	s.env.Uname = func(*unix.Utsname) error { return errors.New("uname failed") }
	if _, err := s.getOSInfo(); err == nil {
		t.Fatal("expected uname error")
	}
}

func TestCStringWithoutNullTerminator(t *testing.T) {
	t.Parallel()
	got := cString([]byte{'a', 'b', 'c'})
	if got != "abc" {
		t.Fatalf("cString = %q, want abc", got)
	}
}

func TestHandleGuestGetOSInfoErrorPath(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)

	s.env.Uname = func(*unix.Utsname) error { return errors.New("boom") }
	if _, err := s.handleGuestGetOSInfo(nil); err == nil {
		t.Fatal("expected handleGuestGetOSInfo error")
	}
}
