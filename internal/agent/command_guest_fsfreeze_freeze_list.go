package agent

import "encoding/json"

type fsfreezeFreezeListArgs struct {
	Mountpoints []string `json:"mountpoints,omitempty"`
}

var fsfreezeFreezeListFunc = fsfreezeFreezeList

func guestFsfreezeFreezeListCommand() commandDefinition {
	return commandDefinition{
		Name:        "guest-fsfreeze-freeze-list",
		Handle:      handleGuestFsfreezeFreezeList,
		AcceptsArgs: true,
	}
}

func handleGuestFsfreezeFreezeList(raw json.RawMessage, state *agentState) (commandResult, error) {
	var args fsfreezeFreezeListArgs
	if err := parseArgs(raw, &args); err != nil {
		return commandResult{}, err
	}
	count, err := fsfreezeFreezeListFunc(args.Mountpoints)
	if err != nil {
		return commandResult{}, err
	}
	if state != nil && count > 0 {
		state.freezeStatus = guestFsfreezeStatusFrozen
	}
	return commandResult{Response: count}, nil
}
