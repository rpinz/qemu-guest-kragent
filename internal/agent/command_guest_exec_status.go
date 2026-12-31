package agent

import "encoding/json"

type execStatusArgs struct {
	PID int `json:"pid"`
}

func guestExecStatusCommand() commandDefinition {
	return commandDefinition{
		Name:        "guest-exec-status",
		Handle:      handleGuestExecStatus,
		AcceptsArgs: true,
	}
}

func handleGuestExecStatus(raw json.RawMessage, state *agentState) (commandResult, error) {
	var args execStatusArgs
	if err := parseArgs(raw, &args); err != nil {
		return commandResult{}, err
	}
	resp, err := state.execs.status(args.PID)
	if err != nil {
		return commandResult{}, err
	}
	return commandResult{Response: resp}, nil
}
