package agent

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

type guestOSInfo struct {
	ID            string `json:"id,omitempty"`
	Name          string `json:"name,omitempty"`
	KernelRelease string `json:"kernel-release,omitempty"`
	KernelVersion string `json:"kernel-version,omitempty"`
	Machine       string `json:"machine,omitempty"`
	PrettyName    string `json:"pretty-name,omitempty"`
	Version       string `json:"version,omitempty"`
	VersionID     string `json:"version-id,omitempty"`
}

var guestOSReleasePath = "/etc/os-release"
var guestUname = unix.Uname

func guestGetOSInfoCommand() commandDefinition {
	return commandDefinition{
		Name:   "guest-get-osinfo",
		Handle: handleGuestGetOSInfo,
	}
}

func handleGuestGetOSInfo(_ json.RawMessage, _ *agentState) (commandResult, error) {
	info, err := getOSInfo()
	if err != nil {
		return commandResult{}, err
	}
	return commandResult{Response: info}, nil
}

func getOSInfo() (guestOSInfo, error) {
	values, err := readOSRelease(guestOSReleasePath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return guestOSInfo{}, err
	}
	uts := unix.Utsname{}
	if err := guestUname(&uts); err != nil {
		return guestOSInfo{}, fmt.Errorf("uname: %w", err)
	}

	name := values["NAME"]
	if name == "" {
		name = "Linux"
	}
	id := values["ID"]
	if id == "" {
		id = strings.ToLower(strings.ReplaceAll(name, " ", "-"))
	}

	return guestOSInfo{
		ID:            id,
		Name:          name,
		KernelRelease: cString(uts.Release[:]),
		KernelVersion: cString(uts.Version[:]),
		Machine:       cString(uts.Machine[:]),
		PrettyName:    values["PRETTY_NAME"],
		Version:       values["VERSION"],
		VersionID:     values["VERSION_ID"],
	}, nil
}

func cString(v []byte) string {
	n := bytes.IndexByte(v, 0)
	if n < 0 {
		n = len(v)
	}
	return string(v[:n])
}

func readOSRelease(path string) (map[string]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for line := range strings.SplitSeq(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if unquoted, err := strconv.Unquote(v); err == nil {
			v = unquoted
		} else {
			v = strings.Trim(v, `"'`)
		}
		out[k] = v
	}
	return out, nil
}
