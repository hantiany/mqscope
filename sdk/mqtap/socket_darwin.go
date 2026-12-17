package mqtap

import "golang.org/x/sys/unix"

func peerCredentials(fd int, needPID bool) (uid, pid int, err error) {
	cred, err := unix.GetsockoptXucred(fd, unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
	if err != nil {
		return 0, 0, err
	}
	// A sender may close before Accept completes. Darwin keeps its UID
	// available but LOCAL_PEERPID then returns ENOTCONN. Only the sender
	// needs a PID to verify the listener named by MQSCOPE_TAP.
	if needPID {
		pid, err = unix.GetsockoptInt(fd, unix.SOL_LOCAL, unix.LOCAL_PEERPID)
	}
	return int(cred.Uid), pid, err
}

func restrictSocket(path string) error {
	return unix.Fchmodat(unix.AT_FDCWD, path, 0600, unix.AT_SYMLINK_NOFOLLOW)
}
