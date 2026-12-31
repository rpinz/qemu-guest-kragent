package qga

import (
	"encoding/json"
	"testing"
)

func TestDecodeMessage(t *testing.T) {
	t.Parallel()

	msg, err := DecodeMessage(json.RawMessage(`{"execute":"guest-sync","arguments":{"id":1},"id":{"c":2}}`))
	if err != nil || msg.Execute != "guest-sync" || string(msg.Arguments) != `{"id":1}` || string(msg.ID) != `{"c":2}` {
		t.Fatalf("DecodeMessage = (%+v, %v)", msg, err)
	}
	for _, raw := range []string{
		`[]`, `null`, `{}`, `{"execute":null}`, `{"execute":1}`,
		`{"execute":"x","extra":1}`, `{"execute":"x","arguments":[]}`, `{"execute":"x","arguments":null}`,
	} {
		if _, err := DecodeMessage(json.RawMessage(raw)); err == nil {
			t.Errorf("DecodeMessage accepted %s", raw)
		}
	}
	msg, _ = DecodeMessage(json.RawMessage(`{"execute":1,"id":"keep"}`))
	if string(msg.ID) != `"keep"` {
		t.Fatalf("invalid request lost its id: %+v", msg)
	}
}
