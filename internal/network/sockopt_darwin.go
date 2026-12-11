//go:build darwin || freebsd || openbsd || netbsd

package network

import (
	"fmt"
	"net"
	"syscall"
)

func reuseAddrControl(_, _ string, c syscall.RawConn) error {
	var ctrlErr error
	if err := c.Control(func(fd uintptr) {
		ctrlErr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
	}); err != nil {
		return err
	}
	return ctrlErr
}

func reusePortUDPControl(network, _ string, c syscall.RawConn) error {
	var ctrlErr error
	if err := c.Control(func(fd uintptr) {
		if err := syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1); err != nil {
			ctrlErr = err
			return
		}
		if err := syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEPORT, 1); err != nil {
			ctrlErr = err
			return
		}
		_ = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_BROADCAST, 1)
		if network != "udp6" {
			_ = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_LOOP, 1)
			_ = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_TTL, 1)
		}
	}); err != nil {
		return err
	}
	return ctrlErr
}

func joinIPv4Multicast(pc net.PacketConn, group net.IP, iface *net.Interface) error {
	ip4 := group.To4()
	if ip4 == nil {
		return fmt.Errorf("multicast group %v is not IPv4", group)
	}
	sc, ok := pc.(syscall.Conn)
	if !ok {
		return fmt.Errorf("packet conn %T does not implement syscall.Conn", pc)
	}
	rc, err := sc.SyscallConn()
	if err != nil {
		return err
	}

	var mreq syscall.IPMreq
	copy(mreq.Multiaddr[:], ip4)
	if iface != nil {
		if ifIP := firstInterfaceIPv4(iface); ifIP != nil {
			copy(mreq.Interface[:], ifIP)
		} else {
			return fmt.Errorf("interface %s has no IPv4 address", iface.Name)
		}
	}

	var sockErr error
	if err := rc.Control(func(fd uintptr) {
		sockErr = syscall.SetsockoptIPMreq(int(fd), syscall.IPPROTO_IP, syscall.IP_ADD_MEMBERSHIP, &mreq)
	}); err != nil {
		return err
	}
	return sockErr
}
