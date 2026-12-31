package agent

import (
	"encoding/json"
	"errors"
	"log"
	"time"

	"golang.org/x/sys/unix"
)

type shutdownArgs struct {
	Mode *string `json:"mode,omitempty"`
}

var guestShutdownDelay = 250 * time.Millisecond
var guestShutdownReboot = unix.Reboot

// LINUX_REBOOT_CMD_HALT exceeds MaxInt32, so convert it at run time to keep
// its bit pattern on 32-bit targets.
var rebootCmdHaltBits uint32 = unix.LINUX_REBOOT_CMD_HALT
var rebootCmdHalt = int(rebootCmdHaltBits)

func guestShutdownCommand() commandDefinition {
	return commandDefinition{
		Name:        "guest-shutdown",
		Handle:      handleGuestShutdown,
		AcceptsArgs: true,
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
	mode := "powerdown"
	if args.Mode != nil {
		mode = *args.Mode
	}
	switch mode {
	case "powerdown":
		rebootCmd = unix.LINUX_REBOOT_CMD_POWER_OFF
	case "reboot":
		rebootCmd = unix.LINUX_REBOOT_CMD_RESTART
	case "halt":
		rebootCmd = rebootCmdHalt
	default:
		return errors.New("invalid shutdown mode")
	}

	delay, reboot := guestShutdownDelay, guestShutdownReboot
	go func() {
		time.Sleep(delay)
		if err := reboot(rebootCmd); err != nil {
			log.Printf("guest-shutdown %s: %v", mode, err)
		}
	}()
	return nil
}
