package commands

import "github.com/rpinz/qemu-guest-kragent/internal/qga"

// Commands lists every command in the order guest-info reports them. The
// handlers are bound to s and share its state.
func (s *Service) Commands() []qga.Command {
	return []qga.Command{
		s.guestSyncDelimitedCommand(),
		s.guestSyncCommand(),
		s.guestPingCommand(),
		s.guestInfoCommand(),
		s.guestGetTimeCommand(),
		s.guestSetTimeCommand(),
		s.guestGetHostNameCommand(),
		s.guestGetTimezoneCommand(),
		s.guestGetUsersCommand(),
		s.guestGetOSInfoCommand(),
		s.guestGetFSInfoCommand(),
		s.guestGetLoadCommand(),
		s.guestGetCPUStatsCommand(),
		s.guestGetDiskStatsCommand(),
		s.guestGetDisksCommand(),
		s.guestNetworkGetInterfacesCommand(),
		s.guestNetworkGetRouteCommand(),
		s.guestShutdownCommand(),
		s.guestSuspendDiskCommand(),
		s.guestSuspendRAMCommand(),
		s.guestSuspendHybridCommand(),
		s.guestFileOpenCommand(),
		s.guestFileCloseCommand(),
		s.guestFileReadCommand(),
		s.guestFileWriteCommand(),
		s.guestFileSeekCommand(),
		s.guestFileFlushCommand(),
		s.guestFsfreezeFreezeCommand(),
		s.guestFsfreezeFreezeListCommand(),
		s.guestFsfreezeThawCommand(),
		s.guestFsfreezeStatusCommand(),
		s.guestFstrimCommand(),
		s.guestExecCommand(),
		s.guestExecStatusCommand(),
	}
}
