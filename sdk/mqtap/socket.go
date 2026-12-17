//go:build darwin || linux

package mqtap

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	supported  = true
	dirPrefix  = "mqscope-"
	dirMode    = os.ModeDir | 0700
	socketMode = os.ModeSocket | 0600
	maxPath    = len(unix.RawSockaddrUnix{}.Path) - 1
	// Room for the base64 body and four JSON-escaped metadata fields.
	maxFrame = 128 << 10
)

func socketName(pid int) string {
	return strconv.Itoa(pid) + ".sock"
}

func owned(path string, mode os.FileMode) bool {
	info, err := os.Lstat(path)
	if err != nil || info.Mode() != mode {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid()
}

// Check the credentials of the connected peer even if all path checks passed.
// The sender also matches the receiver's PID against the advertised filename.
func trustedPeer(c *net.UnixConn, path string) bool {
	raw, err := c.SyscallConn()
	if err != nil {
		return false
	}
	var ok bool
	err = raw.Control(func(fd uintptr) {
		uid, pid, err := peerCredentials(int(fd), path != "")
		ok = err == nil && uid == os.Geteuid() &&
			(path == "" || (pid > 0 && filepath.Base(path) == socketName(pid)))
	})
	return err == nil && ok
}

func send(path string, m Message) {
	if !filepath.IsAbs(path) || len(path) > maxPath {
		return
	}
	dir := filepath.Dir(path)
	if !strings.HasPrefix(filepath.Base(dir), dirPrefix) ||
		!owned(dir, dirMode) || !owned(path, socketMode) {
		return
	}
	if real, err := filepath.EvalSymlinks(path); err != nil || real != path {
		return
	}
	const timeout = 100 * time.Millisecond
	c, err := net.DialTimeout("unix", path, timeout)
	if err != nil {
		return
	}
	defer c.Close()
	if !trustedPeer(c.(*net.UnixConn), path) || os.Getenv(envKey) != path {
		return
	}
	if c.SetWriteDeadline(time.Now().Add(timeout)) == nil {
		_ = json.NewEncoder(c).Encode(m)
	}
}

// Never follow a replacement symlink or recursively remove a directory.
func cleanup(path string, original os.FileInfo) {
	current, err := os.Lstat(path)
	if err != nil || !os.SameFile(original, current) || current.Mode().Type() != original.Mode().Type() {
		return
	}
	switch current.Mode().Type() {
	case os.ModeSocket:
		_ = unix.Unlink(path)
	case os.ModeDir:
		_ = unix.Rmdir(path)
	}
}

func listen(ctx context.Context, ready func(string), emit func(Message)) error {
	if ctx.Err() != nil {
		return nil
	}
	if ready == nil || emit == nil {
		return errors.New("mqtap: both ready and emit callbacks are required")
	}
	tmp, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		return fmt.Errorf("mqtap: resolve temporary directory: %w", err)
	}
	if !filepath.IsAbs(tmp) {
		return errors.New("mqtap: temporary directory must be absolute")
	}
	dir, err := os.MkdirTemp(tmp, dirPrefix)
	if err != nil {
		return fmt.Errorf("mqtap: create private directory: %w", err)
	}
	d, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("mqtap: inspect private directory: %w", err)
	}
	defer cleanup(dir, d)
	if d.Mode() != dirMode {
		return errors.New("mqtap: expected a private directory with mode 0700")
	}
	path := filepath.Join(dir, socketName(os.Getpid()))
	if len(path) > maxPath {
		return errors.New("mqtap: socket path too long (choose a shorter TMPDIR)")
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return fmt.Errorf("mqtap: bind local socket: %w", err)
	}
	ln.SetUnlinkOnClose(false)
	defer ln.Close()
	sock, err := os.Lstat(path)
	if err != nil || sock.Mode().Type() != os.ModeSocket {
		return errors.New("mqtap: could not verify the bound socket")
	}
	defer cleanup(path, sock)
	if err := restrictSocket(path); err != nil {
		return fmt.Errorf("mqtap: restrict socket permissions: %w", err)
	}
	if info, err := os.Lstat(path); err != nil || info.Mode() != socketMode || !os.SameFile(info, sock) {
		return errors.New("mqtap: expected a private socket with mode 0600")
	}
	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()
	if ctx.Err() == nil {
		ready(path)
	}
	for ctx.Err() == nil {
		c, err := ln.AcceptUnix()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("mqtap: accept connection: %w", err)
		}
		if m, ok := receive(c); ok && ctx.Err() == nil {
			emit(m)
		}
	}
	return nil
}

// Closing the connection ends a single frame. A stalled or oversized writer
// must not tie up the listener or force an unbounded allocation.
func receive(c *net.UnixConn) (Message, bool) {
	defer c.Close()
	if !trustedPeer(c, "") || c.SetReadDeadline(time.Now().Add(250*time.Millisecond)) != nil {
		return Message{}, false
	}
	data, err := io.ReadAll(io.LimitReader(c, maxFrame+1))
	var m Message
	if err != nil || len(data) > maxFrame || json.Unmarshal(data, &m) != nil || !m.Valid() {
		return Message{}, false
	}
	return m, true
}
