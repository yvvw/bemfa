package action

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net"
)

const (
	magicPacketSize = 102
)

type ifaceAddrsFunc func(name string) ([]net.Addr, error)

// WOLSender broadcasts Wake-on-LAN magic packets over UDP.
type WOLSender struct {
	targetAddr  *net.UDPAddr
	lookupIface ifaceAddrsFunc
	logger      *slog.Logger
}

func magicPacket(mac string) ([]byte, error) {
	addr, err := net.ParseMAC(mac)
	if err != nil || len(addr) != 6 {
		return nil, fmt.Errorf("invalid 6-byte MAC %q", mac)
	}
	return append(bytes.Repeat([]byte{0xff}, 6), bytes.Repeat(addr, 16)...), nil
}

func NewWOLSender() *WOLSender {
	return &WOLSender{targetAddr: &net.UDPAddr{IP: net.IPv4bcast, Port: 9}, lookupIface: systemInterfaceAddrs, logger: slog.Default()}
}

func (w *WOLSender) Wake(ctx context.Context, bs []byte, iface string) error {
	var laddr *net.UDPAddr
	if iface != "" {
		addrs, err := w.lookupIface(iface)
		if err != nil {
			return err
		}
		laddr, err = selectIPv4Addr(iface, addrs)
		if err != nil {
			return err
		}
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := net.DialUDP("udp4", laddr, w.targetAddr)
	if err != nil {
		return err
	}
	defer func() {
		_ = conn.Close()
	}()

	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetWriteDeadline(deadline); err != nil {
			return err
		}
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	if err := ctx.Err(); err != nil {
		return err
	}
	n, err := conn.Write(bs)
	if err == nil && n != magicPacketSize {
		err = fmt.Errorf("magic packet sent was %d bytes (expected %d bytes sent)", n, magicPacketSize)
	}
	if err != nil {
		return err
	}

	w.logger.Info("magic packet sent", "iface", iface)
	return nil
}

func systemInterfaceAddrs(name string) ([]net.Addr, error) {
	ief, err := net.InterfaceByName(name)
	if err != nil {
		return nil, err
	}
	return ief.Addrs()
}

func selectIPv4Addr(iface string, addrs []net.Addr) (*net.UDPAddr, error) {
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok {
			continue
		}
		if !ipNet.IP.IsLoopback() && ipNet.IP.To4() != nil {
			return &net.UDPAddr{
				IP: ipNet.IP,
			}, nil
		}
	}
	return nil, fmt.Errorf("no IPv4 address associated with interface %s", iface)
}
