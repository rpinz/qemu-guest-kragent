package main

import (
	"encoding/json"
	"os"
	osuser "os/user"
	"sort"
	"strings"
)

type guestUser struct {
	User      string  `json:"user"`
	LoginTime float64 `json:"login-time"`
	Domain    string  `json:"domain,omitempty"`
}

var guestUsersProvider = discoverGuestUsers
var guestUsersGetenv = os.Getenv
var guestUsersCurrent = osuser.Current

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
	names := map[string]struct{}{}

	if envUser := strings.TrimSpace(guestUsersGetenv("USER")); envUser != "" {
		names[envUser] = struct{}{}
	}
	current, err := guestUsersCurrent()
	if err == nil {
		if username := strings.TrimSpace(current.Username); username != "" {
			names[username] = struct{}{}
		}
	}
	if len(names) == 0 {
		names["unknown"] = struct{}{}
	}

	ordered := make([]string, 0, len(names))
	for name := range names {
		ordered = append(ordered, name)
	}
	sort.Strings(ordered)

	out := make([]guestUser, 0, len(ordered))
	for _, name := range ordered {
		out = append(out, guestUser{
			User:      name,
			LoginTime: 0,
		})
	}
	return out, nil
}
