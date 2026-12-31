package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/umegbewe/go-utmp"
)

type guestUser struct {
	User      string  `json:"user"`
	LoginTime float64 `json:"login-time"`
	Domain    string  `json:"domain,omitempty"`
}

var guestUsersProvider = discoverGuestUsers
var guestUsersReadUtmp = func(path string) ([]utmp.Record, error) {
	return utmp.ReadFile(path)
}

var guestUsersUtmpPaths = []string{"/run/utmp", "/var/run/utmp"}

func guestGetUsersCommand() commandDefinition {
	return commandDefinition{
		Name:   "guest-get-users",
		Handle: handleGuestGetUsers,
	}
}

func handleGuestGetUsers(_ json.RawMessage, _ *agentState) (commandResult, error) {
	users, err := guestUsersProvider()
	if err != nil {
		return commandResult{}, err
	}
	return commandResult{Response: users}, nil
}

func discoverGuestUsers() ([]guestUser, error) {
	var records []utmp.Record
	found := false
	for _, path := range guestUsersUtmpPaths {
		var err error
		records, err = guestUsersReadUtmp(path)
		if err == nil {
			found = true
			break
		}
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		return nil, fmt.Errorf("read guest login sessions from %s: %w", path, err)
	}
	if !found {
		return []guestUser{}, nil
	}

	earliestLogin := make(map[string]time.Time)
	for _, session := range utmp.LiveUsers(records) {
		name := strings.TrimSpace(session.User)
		if name == "" {
			continue
		}
		login, exists := earliestLogin[name]
		if !exists || session.Login.Before(login) {
			earliestLogin[name] = session.Login
		}
	}

	ordered := make([]string, 0, len(earliestLogin))
	for name := range earliestLogin {
		ordered = append(ordered, name)
	}
	sort.Strings(ordered)

	out := make([]guestUser, 0, len(ordered))
	for _, name := range ordered {
		login := earliestLogin[name]
		out = append(out, guestUser{
			User:      name,
			LoginTime: float64(login.Unix()) + float64(login.Nanosecond())/1e9,
		})
	}
	return out, nil
}
