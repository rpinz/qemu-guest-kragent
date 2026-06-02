package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"golang.org/x/sys/unix"
)

type shutdownArgs struct {
	Mode string `json:"mode,omitempty"`
}

var guestShutdownDelay = 250 * time.Millisecond
var guestShutdownReboot = unix.Reboot

func guestShutdownCommand() commandDefinition {
	return commandDefinition{
		Name:   "guest-shutdown",
		Handle: handleGuestShutdown,
	}
}

func handleGuestShutdown(raw json.RawMessage, _ *agentState) (commandResult, error) {
	if err := handleShutdown(raw); err != nil {
		return commandResult{}, err
	}
	return commandResult{}, nil
}

func handleShutdown(raw json.RawMessage) error {
	var args shutdownArgs
	if err := parseArgs(raw, &args); err != nil {
		return err
	}
	var rebootCmd int
	switch args.Mode {
	case "", "powerdown":
		rebootCmd = unix.LINUX_REBOOT_CMD_POWER_OFF
	case "reboot":
		rebootCmd = unix.LINUX_REBOOT_CMD_RESTART
	case "halt":
		rebootCmd = unix.LINUX_REBOOT_CMD_HALT
	default:
		return errors.New("invalid shutdown mode")
	}

	if guestShutdownDelay > 0 {
		time.Sleep(guestShutdownDelay)
	}
	if err := guestShutdownReboot(rebootCmd); err != nil {
		return fmt.Errorf("reboot for mode %q failed: %w", args.Mode, err)
	}
	return nil
}
