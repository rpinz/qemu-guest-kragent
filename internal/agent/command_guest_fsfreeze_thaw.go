package agent

import "encoding/json"

var fsfreezeThawFunc = fsfreezeThaw

func guestFsfreezeThawCommand() commandDefinition {
	return commandDefinition{
		Name:           "guest-fsfreeze-thaw",
		Handle:         handleGuestFsfreezeThaw,
		SafeWhenFrozen: true,
	}
}

func handleGuestFsfreezeThaw(_ json.RawMessage, state *agentState) (commandResult, error) {
	count, err := fsfreezeThawFunc()
	if err != nil {
		return commandResult{}, err
	}
	state.freezeStatus = guestFsfreezeStatusThawed
	return commandResult{Response: count}, nil
}
