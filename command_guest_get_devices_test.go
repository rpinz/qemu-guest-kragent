package main

import "testing"

func TestHandleGuestGetDevices(t *testing.T) {
	prev := guestDevicesProvider
	t.Cleanup(func() { guestDevicesProvider = prev })

	guestDevicesProvider = func() ([]guestDeviceInfo, error) {
		date := int64(1710000000000000000)
		return []guestDeviceInfo{{
			DriverName:    "virtio-blk",
			DriverDate:    &date,
			DriverVersion: "1.0",
		}}, nil
	}

	result, err := handleGuestGetDevices(nil, nil)
	if err != nil {
		t.Fatalf("handleGuestGetDevices: %v", err)
	}
	devices, ok := result.Response.([]guestDeviceInfo)
	if !ok {
		t.Fatalf("response type = %T, want []guestDeviceInfo", result.Response)
	}
	if len(devices) != 1 || devices[0].DriverName != "virtio-blk" {
		t.Fatalf("devices = %#v, want virtio-blk", devices)
	}
}
