package agent

import "encoding/json"

type fileOpenArgs struct {
	Path string  `json:"path"`
	Mode *string `json:"mode,omitempty"`
}

func guestFileOpenCommand() commandDefinition {
	return commandDefinition{
		Name:        "guest-file-open",
		Handle:      handleGuestFileOpen,
		AcceptsArgs: true,
	}
}

func handleGuestFileOpen(raw json.RawMessage, state *agentState) (commandResult, error) {
	var args fileOpenArgs
	if err := parseArgs(raw, &args); err != nil {
		return commandResult{}, err
	}
	mode := fileDefaultMode
	if args.Mode != nil {
		mode = *args.Mode
	}
	files, err := state.fileHandles()
	if err != nil {
		return commandResult{}, err
	}
	handle, err := files.open(args.Path, mode)
	if err != nil {
		return commandResult{}, err
	}
	return commandResult{Response: handle}, nil
}
