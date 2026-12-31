package commands

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"

	"github.com/umegbewe/go-utmp"
)

type guestUser struct {
	User      string  `json:"user"`
	LoginTime float64 `json:"login-time"`
	Domain    string  `json:"domain,omitempty"`
}

func (s *Service) guestGetUsersCommand() qga.Command {
	return qga.Command{
		Name:   "guest-get-users",
		Handle: s.handleGuestGetUsers,
	}
}

func (s *Service) handleGuestGetUsers(_ json.RawMessage) (qga.Result, error) {
	users, err := s.discoverGuestUsers()
	if err != nil {
		return qga.Result{}, err
	}
	return qga.Result{Response: users}, nil
}

func (s *Service) discoverGuestUsers() ([]guestUser, error) {
	var records []utmp.Record
	found := false
	for _, path := range s.env.Paths.Utmp {
		var err error
		records, err = s.env.ReadUtmp(path)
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
