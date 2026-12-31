package commands

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"

	"golang.org/x/sys/unix"
)

type shutdownArgs struct {
	Mode *string `json:"mode,omitempty"`
}

// LINUX_REBOOT_CMD_HALT exceeds MaxInt32, so convert it at run time to keep
// its bit pattern on 32-bit targets.
var rebootCmdHaltBits uint32 = unix.LINUX_REBOOT_CMD_HALT
var rebootCmdHalt = int(rebootCmdHaltBits)

func (s *Service) guestShutdownCommand() qga.Command {
	return qga.Command{
		Name:              "guest-shutdown",
		Handle:            s.handleGuestShutdown,
		NoSuccessResponse: true,
		AcceptsArgs:       true,
	}
}

func (s *Service) handleGuestShutdown(raw json.RawMessage) (qga.Result, error) {
	if err := s.handleShutdown(raw); err != nil {
		return qga.Result{}, err
	}
	return qga.Result{}, nil
}

func (s *Service) handleShutdown(raw json.RawMessage) error {
	var args shutdownArgs
	if err := qga.ParseArgs(raw, &args); err != nil {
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

	if err := s.env.Reboot(rebootCmd); err != nil {
		return fmt.Errorf("guest-shutdown %s: %w", mode, err)
	}
	return nil
}
