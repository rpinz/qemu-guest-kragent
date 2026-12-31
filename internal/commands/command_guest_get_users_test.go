package commands

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/umegbewe/go-utmp"
)

func TestHandleGuestGetUsers(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)

	s.env.ReadUtmp = func(string) ([]utmp.Record, error) {
		return []utmp.Record{{Type: utmp.UserProcess, User: "barista", Line: "tty1", Time: time.Unix(123, 0)}}, nil
	}

	result, err := s.handleGuestGetUsers(nil)
	if err != nil {
		t.Fatalf("handleGuestGetUsers: %v", err)
	}
	users, ok := result.Response.([]guestUser)
	if !ok {
		t.Fatalf("response type = %T, want []guestUser", result.Response)
	}
	if len(users) != 1 || users[0].User != "barista" {
		t.Fatalf("users = %#v, want barista", users)
	}
}

func TestDiscoverGuestUsersReturnsActiveSessionsAndEarliestLogin(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)

	firstLogin := time.Unix(100, 250_000_000)
	laterLogin := time.Unix(200, 500_000_000)
	s.env.ReadUtmp = func(path string) ([]utmp.Record, error) {
		if path != s.env.Paths.Utmp[0] {
			t.Fatalf("utmp path = %q, want %q", path, s.env.Paths.Utmp[0])
		}
		return []utmp.Record{
			{Type: utmp.UserProcess, User: "barista", Line: "tty1", Time: laterLogin},
			{Type: utmp.UserProcess, User: "barista", Line: "tty2", Time: firstLogin},
			{Type: utmp.UserProcess, User: "guest", Line: "tty3", Time: firstLogin},
			{Type: utmp.DeadProcess, User: "stale", Line: "tty4", Time: firstLogin},
		}, nil
	}

	users, err := s.discoverGuestUsers()
	if err != nil {
		t.Fatalf("discoverGuestUsers: %v", err)
	}
	if len(users) != 2 {
		t.Fatalf("users = %#v, want two active users", users)
	}
	if users[0].User != "barista" || users[0].LoginTime != 100.25 {
		t.Fatalf("first user = %#v, want barista logged in at 100.25", users[0])
	}
	if users[1].User != "guest" || users[1].LoginTime != 100.25 {
		t.Fatalf("second user = %#v, want guest logged in at 100.25", users[1])
	}
}

func TestDiscoverGuestUsersUsesFallbackUtmpPath(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	s.env.Paths.Utmp = []string{"/run/utmp", "/var/run/utmp"}

	var paths []string
	s.env.ReadUtmp = func(path string) ([]utmp.Record, error) {
		paths = append(paths, path)
		if path == s.env.Paths.Utmp[0] {
			return nil, os.ErrNotExist
		}
		if path == s.env.Paths.Utmp[1] {
			return []utmp.Record{}, nil
		}
		t.Fatalf("unexpected utmp path %q", path)
		return nil, nil
	}

	users, err := s.discoverGuestUsers()
	if err != nil {
		t.Fatalf("discoverGuestUsers: %v", err)
	}
	if len(users) != 0 {
		t.Fatalf("users = %#v, want empty result", users)
	}
	if len(paths) != 2 {
		t.Fatalf("utmp paths tried = %v, want both paths", paths)
	}
}

func TestDiscoverGuestUsersReturnsEmptyWhenUtmpFilesAreMissing(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)

	pathsTried := 0
	s.env.ReadUtmp = func(string) ([]utmp.Record, error) {
		pathsTried++
		return nil, os.ErrNotExist
	}

	users, err := s.discoverGuestUsers()
	if err != nil {
		t.Fatalf("discoverGuestUsers: %v", err)
	}
	if len(users) != 0 {
		t.Fatalf("users = %#v, want empty result", users)
	}
	if pathsTried != len(s.env.Paths.Utmp) {
		t.Fatalf("utmp paths tried = %d, want %d", pathsTried, len(s.env.Paths.Utmp))
	}
}

func TestDiscoverGuestUsersPropagatesUtmpReadErrors(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)

	s.env.ReadUtmp = func(string) ([]utmp.Record, error) {
		return nil, errors.New("utmp permission denied")
	}
	if _, err := s.discoverGuestUsers(); err == nil {
		t.Fatal("expected utmp read error")
	}
	if _, err := dispatch(s, "guest-get-users", ""); err == nil {
		t.Fatal("guest-get-users hid the utmp read error")
	}
}
