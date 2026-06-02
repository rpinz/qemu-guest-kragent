package main

import (
	"errors"
	"testing"
)

func TestHandlerProviderErrorPaths(t *testing.T) {
	prevCPU := guestCPUStatsProvider
	prevDev := guestDevicesProvider
	prevDisks := guestDisksProvider
	prevDiskstats := guestDiskStatsProvider
	prevFS := guestFSInfoProvider
	prevHost := guestHostNameFunc
	prevLoad := guestLoadProvider
	prevOS := guestNetworkRoutesProvider
	prevUsers := guestUsersProvider
	t.Cleanup(func() {
		guestCPUStatsProvider = prevCPU
		guestDevicesProvider = prevDev
		guestDisksProvider = prevDisks
		guestDiskStatsProvider = prevDiskstats
		guestFSInfoProvider = prevFS
		guestHostNameFunc = prevHost
		guestLoadProvider = prevLoad
		guestNetworkRoutesProvider = prevOS
		guestUsersProvider = prevUsers
	})

	guestCPUStatsProvider = func() ([]guestCPUStats, error) { return nil, errors.New("boom") }
	if _, err := handleGuestGetCPUStats(nil, nil); err == nil {
		t.Fatal("expected cpu stats provider error")
	}
	guestDevicesProvider = func() ([]guestDeviceInfo, error) { return nil, errors.New("boom") }
	if _, err := handleGuestGetDevices(nil, nil); err == nil {
		t.Fatal("expected devices provider error")
	}
	guestDisksProvider = func() ([]guestDiskInfo, error) { return nil, errors.New("boom") }
	if _, err := handleGuestGetDisks(nil, nil); err == nil {
		t.Fatal("expected disks provider error")
	}
	guestDiskStatsProvider = func() ([]guestDiskStatsInfo, error) { return nil, errors.New("boom") }
	if _, err := handleGuestGetDiskStats(nil, nil); err == nil {
		t.Fatal("expected diskstats provider error")
	}
	guestFSInfoProvider = func() ([]guestFilesystemInfo, error) { return nil, errors.New("boom") }
	if _, err := handleGuestGetFSInfo(nil, nil); err == nil {
		t.Fatal("expected fsinfo provider error")
	}
	guestHostNameFunc = func() (string, error) { return "", errors.New("boom") }
	if _, err := handleGuestGetHostName(nil, nil); err == nil {
		t.Fatal("expected hostname provider error")
	}
	guestLoadProvider = func() (guestLoadAverage, error) { return guestLoadAverage{}, errors.New("boom") }
	if _, err := handleGuestGetLoad(nil, nil); err == nil {
		t.Fatal("expected load provider error")
	}
	guestNetworkRoutesProvider = func() ([]guestNetworkRoute, error) { return nil, errors.New("boom") }
	if _, err := handleGuestNetworkGetRoute(nil, nil); err == nil {
		t.Fatal("expected route provider error")
	}
	guestUsersProvider = func() ([]guestUser, error) { return nil, errors.New("boom") }
	if _, err := handleGuestGetUsers(nil, nil); err == nil {
		t.Fatal("expected users provider error")
	}
}
