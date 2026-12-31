package agent

import "encoding/json"

var fsfreezeFreezeFunc = fsfreezeFreeze

func guestFsfreezeFreezeCommand() commandDefinition {
	return commandDefinition{
		Name:   "guest-fsfreeze-freeze",
		Handle: handleGuestFsfreezeFreeze,
	}
}

func handleGuestFsfreezeFreeze(_ json.RawMessage, state *agentState) (commandResult, error) {
	count, err := fsfreezeFreezeFunc()
	if err != nil {
		return commandResult{}, err
	}
	if state != nil && count > 0 {
		state.freezeStatus = guestFsfreezeStatusFrozen
	}
	return commandResult{Response: count}, nil
}
