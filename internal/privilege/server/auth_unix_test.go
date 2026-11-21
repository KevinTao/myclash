//go:build darwin || linux

package server

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
)

// acceptOn 在一个真实 unix socket 上等待一个连接。
func acceptOn(t *testing.T, ln net.Listener) net.Conn {
	t.Helper()
	done := make(chan net.Conn, 1)
	errCh := make(chan error, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			errCh <- err
			return
		}
		done <- conn
	}()
	select {
	case conn := <-done:
		return conn
	case err := <-errCh:
		t.Fatalf("Accept: %v", err)
		return nil
	}
}

// dialUnix 连接一个真实 unix socket。
func dialUnix(t *testing.T, path string) net.Conn {
	t.Helper()
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	return conn
}

func TestCheckPeer_AllowsInstalledUser(t *testing.T) {
	dir := shortTempDir(t)
	path := filepath.Join(dir, "helper.sock")
	ln, err := listen(path, uint32(os.Getgid()))
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer func() { _ = ln.Close() }()

	client := dialUnix(t, path)
	defer func() { _ = client.Close() }()
	serverConn := acceptOn(t, ln)
	defer func() { _ = serverConn.Close() }()

	rec := InstallRecord{UID: uint32(os.Getuid()), GID: uint32(os.Getgid())}
	if err := CheckPeer(serverConn, rec); err != nil {
		t.Fatalf("安装用户应被允许: %v", err)
	}
}

func TestCheckPeer_RejectsOtherUser(t *testing.T) {
	dir := shortTempDir(t)
	path := filepath.Join(dir, "helper.sock")
	ln, err := listen(path, uint32(os.Getgid()))
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer func() { _ = ln.Close() }()

	client := dialUnix(t, path)
	defer func() { _ = client.Close() }()
	serverConn := acceptOn(t, ln)
	defer func() { _ = serverConn.Close() }()

	rec := InstallRecord{UID: uint32(os.Getuid()) + 1, GID: uint32(os.Getgid())}
	if err := CheckPeer(serverConn, rec); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("err = %v, want ErrUnauthorized", err)
	}
}
