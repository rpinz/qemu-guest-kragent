package commands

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

// writeSysfs writes a sysfs value such as a power mode. Writing
// /sys/power/state blocks while the guest is suspended and returns after resume.
func writeSysfs(path, value string) error {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = f.WriteString(value)
	return errors.Join(err, f.Close())
}

// readPowerModes returns the whitespace-separated modes in a sysfs power file
// and the mode marked active with brackets, if any.
func (s *Service) readPowerModes(path string) (map[string]bool, string, error) {
	raw, err := s.env.ReadFile(path)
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

func (s *Service) writePowerMode(path, value string) error {
	if err := s.env.WriteFile(path, value); err != nil {
		return fmt.Errorf("suspend: cannot write '%s' to '%s': %w", value, path, err)
	}
	return nil
}

func (s *Service) guestSuspend(mode suspendMode) error {
	states, _, err := s.readPowerModes(s.env.Paths.PowerState)
	if err != nil {
		return errSuspendUnsupported
	}
	switch mode {
	case suspendModeDisk:
		if !states["disk"] {
			return errSuspendUnsupported
		}
		return s.writePowerMode(s.env.Paths.PowerState, "disk")
	case suspendModeRAM:
		if !states["mem"] {
			return errSuspendUnsupported
		}
		return s.writePowerMode(s.env.Paths.PowerState, "mem")
	case suspendModeHybrid:
		return s.guestSuspendHybrid(states)
	default:
		return fmt.Errorf("unknown guest suspend mode %d", mode)
	}
}

// Hybrid suspend writes the hibernation image, then suspends to RAM instead of
// powering off, using the kernel's "suspend" hibernation mode.
func (s *Service) guestSuspendHybrid(states map[string]bool) error {
	diskModes, previous, err := s.readPowerModes(s.env.Paths.PowerDisk)
	if err != nil || !states["disk"] || !diskModes["suspend"] || previous == "" {
		return errSuspendUnsupported
	}
	if previous != "suspend" {
		if err := s.writePowerMode(s.env.Paths.PowerDisk, "suspend"); err != nil {
			return err
		}
	}
	suspendErr := s.writePowerMode(s.env.Paths.PowerState, "disk")
	if previous == "suspend" {
		return suspendErr
	}
	if restoreErr := s.writePowerMode(s.env.Paths.PowerDisk, previous); restoreErr != nil {
		if suspendErr != nil {
			return errors.Join(suspendErr, restoreErr)
		}
		log.Printf("guest-suspend-hybrid: %v", restoreErr)
	}
	return suspendErr
}
