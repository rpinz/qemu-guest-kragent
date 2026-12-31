package agent

import "encoding/json"

func guestExecCommand() commandDefinition {
	return commandDefinition{
		Name:        "guest-exec",
		Handle:      handleGuestExec,
		AcceptsArgs: true,
	}
}

func handleGuestExec(raw json.RawMessage, state *agentState) (commandResult, error) {
	var args execArgs
	if err := parseArgs(raw, &args); err != nil {
		return commandResult{}, err
	}
	resp, err := state.execs.start(args)
	if err != nil {
		return commandResult{}, err
	}
	return commandResult{Response: resp}, nil
}
