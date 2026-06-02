package main

import "testing"

func TestHandleGuestGetUsers(t *testing.T) {
	prev := guestUsersProvider
	t.Cleanup(func() { guestUsersProvider = prev })

	guestUsersProvider = func() ([]guestUser, error) {
		return []guestUser{{User: "barista", LoginTime: 123}}, nil
	}

	result, err := handleGuestGetUsers(nil, nil)
	if err != nil {
		t.Fatalf("handleGuestGetUsers: %v", err)
	}
	users, ok := result.Response.([]guestUser)
	if !ok {
		t.Fatalf("response type = %T, want []guestUser", result.Response)
	}
	if len(users) != 1 || users[0].User != "barista" {
		t.Fatalf("users = %#v, want barista", users)
	}
}
