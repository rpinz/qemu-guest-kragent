package agent

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/umegbewe/go-utmp"
)

func TestHandleGuestGetUsers(t *testing.T) {
	prev := guestUsersProvider
	t.Cleanup(func() { guestUsersProvider = prev })

	guestUsersProvider = func() ([]guestUser, error) {
		return []guestUser{{User: "barista", LoginTime: 123}}, nil
	}

	result, err := handleGuestGetUsers(nil, nil)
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
	prevRead := guestUsersReadUtmp
	t.Cleanup(func() { guestUsersReadUtmp = prevRead })

	firstLogin := time.Unix(100, 250_000_000)
	laterLogin := time.Unix(200, 500_000_000)
	guestUsersReadUtmp = func(path string) ([]utmp.Record, error) {
		if path != guestUsersUtmpPaths[0] {
			t.Fatalf("utmp path = %q, want %q", path, guestUsersUtmpPaths[0])
		}
		return []utmp.Record{
			{Type: utmp.UserProcess, User: "barista", Line: "tty1", Time: laterLogin},
			{Type: utmp.UserProcess, User: "barista", Line: "tty2", Time: firstLogin},
			{Type: utmp.UserProcess, User: "guest", Line: "tty3", Time: firstLogin},
			{Type: utmp.DeadProcess, User: "stale", Line: "tty4", Time: firstLogin},
		}, nil
	}

	users, err := discoverGuestUsers()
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
	prevRead := guestUsersReadUtmp
	t.Cleanup(func() { guestUsersReadUtmp = prevRead })

	var paths []string
	guestUsersReadUtmp = func(path string) ([]utmp.Record, error) {
		paths = append(paths, path)
		if path == guestUsersUtmpPaths[0] {
			return nil, os.ErrNotExist
		}
		if path == guestUsersUtmpPaths[1] {
			return []utmp.Record{}, nil
		}
		t.Fatalf("unexpected utmp path %q", path)
		return nil, nil
	}

	users, err := discoverGuestUsers()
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
	prevRead := guestUsersReadUtmp
	t.Cleanup(func() { guestUsersReadUtmp = prevRead })

	pathsTried := 0
	guestUsersReadUtmp = func(string) ([]utmp.Record, error) {
		pathsTried++
		return nil, os.ErrNotExist
	}

	users, err := discoverGuestUsers()
	if err != nil {
		t.Fatalf("discoverGuestUsers: %v", err)
	}
	if len(users) != 0 {
		t.Fatalf("users = %#v, want empty result", users)
	}
	if pathsTried != len(guestUsersUtmpPaths) {
		t.Fatalf("utmp paths tried = %d, want %d", pathsTried, len(guestUsersUtmpPaths))
	}
}

func TestDiscoverGuestUsersPropagatesUtmpReadErrors(t *testing.T) {
	prevRead := guestUsersReadUtmp
	t.Cleanup(func() { guestUsersReadUtmp = prevRead })

	guestUsersReadUtmp = func(string) ([]utmp.Record, error) {
		return nil, errors.New("utmp permission denied")
	}
	if _, err := discoverGuestUsers(); err == nil {
		t.Fatal("expected utmp read error")
	}
}
