//go:build !darwin && !freebsd && !openbsd && !netbsd && !linux

package network

import (
	"net"
	"syscall"
)

func reuseAddrControl(_, _ string, _ syscall.RawConn) error {
	return nil
}

func reusePortUDPControl(_, _ string, _ syscall.RawConn) error {
	return nil
}

func joinIPv4Multicast(_ net.PacketConn, _ net.IP, _ *net.Interface) error {
	return nil
}
