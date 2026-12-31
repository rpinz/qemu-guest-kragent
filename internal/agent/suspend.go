package agent

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
)

type suspendMode int

const (
	suspendModeDisk suspendMode = iota
	suspendModeRAM
	suspendModeHybrid
)

var errSuspendUnsupported = errors.New("the requested suspend mode is not supported by the guest")

var guestPowerStatePath = "/sys/power/state"
var guestPowerDiskPath = "/sys/power/disk"
var guestPowerReadFile = os.ReadFile

// guestPowerWrite writes a sysfs power mode. Writing /sys/power/state blocks
// while the guest is suspended and returns after resume.
var guestPowerWrite = func(path, value string) error {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = f.WriteString(value)
	return errors.Join(err, f.Close())
}

// readPowerModes returns the whitespace-separated modes in a sysfs power file
// and the mode marked active with brackets, if any.
func readPowerModes(path string) (map[string]bool, string, error) {
	raw, err := guestPowerReadFile(path)
	if err != nil {
		return nil, "", err
	}
	modes := map[string]bool{}
	active := ""
	for field := range strings.FieldsSeq(string(bytes.TrimSpace(raw))) {
		if strings.HasPrefix(field, "[") && strings.HasSuffix(field, "]") {
			field = strings.Trim(field, "[]")
			active = field
		}
		modes[field] = true
	}
	return modes, active, nil
}

func writePowerMode(path, value string) error {
	if err := guestPowerWrite(path, value); err != nil {
		return fmt.Errorf("suspend: cannot write '%s' to '%s': %w", value, path, err)
	}
	return nil
}

func guestSuspend(mode suspendMode) error {
	states, _, err := readPowerModes(guestPowerStatePath)
	if err != nil {
		return errSuspendUnsupported
	}
	switch mode {
	case suspendModeDisk:
		if !states["disk"] {
			return errSuspendUnsupported
		}
		return writePowerMode(guestPowerStatePath, "disk")
	case suspendModeRAM:
		if !states["mem"] {
			return errSuspendUnsupported
		}
		return writePowerMode(guestPowerStatePath, "mem")
	case suspendModeHybrid:
		return guestSuspendHybrid(states)
	default:
		return fmt.Errorf("unknown guest suspend mode %d", mode)
	}
}

// Hybrid suspend writes the hibernation image, then suspends to RAM instead of
// powering off, using the kernel's "suspend" hibernation mode.
func guestSuspendHybrid(states map[string]bool) error {
	diskModes, previous, err := readPowerModes(guestPowerDiskPath)
	if err != nil || !states["disk"] || !diskModes["suspend"] || previous == "" {
		return errSuspendUnsupported
	}
	if previous != "suspend" {
		if err := writePowerMode(guestPowerDiskPath, "suspend"); err != nil {
			return err
		}
	}
	suspendErr := writePowerMode(guestPowerStatePath, "disk")
	if previous == "suspend" {
		return suspendErr
	}
	if restoreErr := writePowerMode(guestPowerDiskPath, previous); restoreErr != nil {
		if suspendErr != nil {
			return errors.Join(suspendErr, restoreErr)
		}
		log.Printf("guest-suspend-hybrid: %v", restoreErr)
	}
	return suspendErr
}
