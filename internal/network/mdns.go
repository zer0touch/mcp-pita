package network

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	mdnsMulticastIP = "224.0.0.251"
	mdnsPort        = 5353
	mdnsServiceFQDN = "_mcp-pita._tcp.local."
	mdnsTTLSeconds  = 120

	dnsTypeA   uint16 = 1
	dnsTypePTR uint16 = 12
	dnsTypeTXT uint16 = 16
	dnsTypeSRV uint16 = 33
	dnsClassIN uint16 = 1
)

type mdnsAnnouncement struct {
	InstanceLabel string
	HostFQDN      string
	Port          int
	IPv4s         []net.IP
	TXT           []string
}

type mdnsParsedMessage struct {
	IsQuery       bool
	HasPITAQuery  bool
	IsResponse    bool
	ServiceTarget string
	SRVTarget     string
	SRVPort       int
	TXT           map[string]string
	HostIPv4s     map[string]net.IP
}

func encodeMDNSQuery() []byte {
	buf := make([]byte, 12, 64)
	// Header: ID=0, Flags=0, QDCOUNT=1
	binary.BigEndian.PutUint16(buf[4:6], 1)
	buf = appendDNSName(buf, mdnsServiceFQDN)
	buf = binary.BigEndian.AppendUint16(buf, dnsTypePTR)
	buf = binary.BigEndian.AppendUint16(buf, dnsClassIN)
	return buf
}

func encodeMDNSAnnouncement(ann mdnsAnnouncement) []byte {
	instLabel := sanitizeMDNSLabel(ann.InstanceLabel)
	if instLabel == "" {
		instLabel = "mcp-pita"
	}
	instanceFQDN := instLabel + "." + mdnsServiceFQDN
	hostFQDN := strings.TrimSpace(ann.HostFQDN)
	if hostFQDN == "" {
		hostFQDN = instLabel + ".local."
	}
	if !strings.HasSuffix(hostFQDN, ".") {
		hostFQDN += "."
	}

	var validIPs []net.IP
	for _, ip := range ann.IPv4s {
		if ip4 := ip.To4(); ip4 != nil && !ip4.IsUnspecified() && !ip4.IsLoopback() {
			validIPs = append(validIPs, ip4)
		}
	}

	answerCount := uint16(3 + len(validIPs))
	buf := make([]byte, 12, 512)
	binary.BigEndian.PutUint16(buf[2:4], 0x8400) // Standard query response, authoritative
	binary.BigEndian.PutUint16(buf[6:8], answerCount)

	// 1. PTR _mcp-pita._tcp.local. -> <instance>._mcp-pita._tcp.local.
	ptrRData := appendDNSName(nil, instanceFQDN)
	buf = appendDNSRecord(buf, mdnsServiceFQDN, dnsTypePTR, dnsClassIN, mdnsTTLSeconds, ptrRData)

	// 2. SRV <instance>._mcp-pita._tcp.local.
	srvRData := make([]byte, 6, 6+len(hostFQDN)+2)
	binary.BigEndian.PutUint16(srvRData[4:6], uint16(ann.Port))
	srvRData = appendDNSName(srvRData, hostFQDN)
	buf = appendDNSRecord(buf, instanceFQDN, dnsTypeSRV, dnsClassIN, mdnsTTLSeconds, srvRData)

	// 3. TXT <instance>._mcp-pita._tcp.local.
	var txtRData []byte
	for _, entry := range ann.TXT {
		if len(entry) == 0 {
			continue
		}
		if len(entry) > 255 {
			entry = entry[:255]
		}
		txtRData = append(txtRData, byte(len(entry)))
		txtRData = append(txtRData, entry...)
	}
	if len(txtRData) == 0 {
		txtRData = []byte{0}
	}
	buf = appendDNSRecord(buf, instanceFQDN, dnsTypeTXT, dnsClassIN, mdnsTTLSeconds, txtRData)

	// 4. A records for hostFQDN
	for _, ip4 := range validIPs {
		buf = appendDNSRecord(buf, hostFQDN, dnsTypeA, dnsClassIN, mdnsTTLSeconds, ip4[:4])
	}

	return buf
}

func appendDNSRecord(dst []byte, fqdn string, rtype, rclass uint16, ttl uint32, rdata []byte) []byte {
	dst = appendDNSName(dst, fqdn)
	dst = binary.BigEndian.AppendUint16(dst, rtype)
	dst = binary.BigEndian.AppendUint16(dst, rclass)
	dst = binary.BigEndian.AppendUint32(dst, ttl)
	dst = binary.BigEndian.AppendUint16(dst, uint16(len(rdata)))
	return append(dst, rdata...)
}

func appendDNSName(dst []byte, name string) []byte {
	trimmed := strings.TrimSuffix(strings.TrimSpace(name), ".")
	if trimmed == "" {
		return append(dst, 0)
	}
	for _, label := range strings.Split(trimmed, ".") {
		if label == "" {
			continue
		}
		if len(label) > 63 {
			label = label[:63]
		}
		dst = append(dst, byte(len(label)))
		dst = append(dst, label...)
	}
	return append(dst, 0)
}

func decodeMDNSPacket(pkt []byte) (mdnsParsedMessage, error) {
	if len(pkt) < 12 {
		return mdnsParsedMessage{}, errors.New("mdns packet shorter than DNS header")
	}

	flags := binary.BigEndian.Uint16(pkt[2:4])
	qdCount := int(binary.BigEndian.Uint16(pkt[4:6]))
	anCount := int(binary.BigEndian.Uint16(pkt[6:8]))
	nsCount := int(binary.BigEndian.Uint16(pkt[8:10]))
	arCount := int(binary.BigEndian.Uint16(pkt[10:12]))

	msg := mdnsParsedMessage{
		IsQuery:    (flags & 0x8000) == 0,
		IsResponse: (flags & 0x8000) != 0,
		TXT:        make(map[string]string),
		HostIPv4s:  make(map[string]net.IP),
	}

	off := 12
	for i := 0; i < qdCount; i++ {
		qname, nextOff, err := readDNSName(pkt, off)
		if err != nil {
			return msg, err
		}
		if nextOff+4 > len(pkt) {
			return msg, errors.New("truncated mdns question")
		}
		qtype := binary.BigEndian.Uint16(pkt[nextOff : nextOff+2])
		off = nextOff + 4
		if strings.EqualFold(qname, mdnsServiceFQDN) && qtype == dnsTypePTR {
			msg.HasPITAQuery = true
		}
	}

	totalRR := anCount + nsCount + arCount
	for i := 0; i < totalRR && off < len(pkt); i++ {
		name, nextOff, err := readDNSName(pkt, off)
		if err != nil {
			return msg, err
		}
		if nextOff+10 > len(pkt) {
			return msg, errors.New("truncated mdns record header")
		}
		rtype := binary.BigEndian.Uint16(pkt[nextOff : nextOff+2])
		rdLen := int(binary.BigEndian.Uint16(pkt[nextOff+8 : nextOff+10]))
		rdataOff := nextOff + 10
		if rdataOff+rdLen > len(pkt) {
			return msg, errors.New("truncated mdns record rdata")
		}
		rdataEnd := rdataOff + rdLen

		switch rtype {
		case dnsTypePTR:
			if strings.EqualFold(name, mdnsServiceFQDN) {
				if target, _, err := readDNSName(pkt, rdataOff); err == nil {
					msg.ServiceTarget = target
				}
			}
		case dnsTypeSRV:
			if strings.HasSuffix(strings.ToLower(name), strings.ToLower(mdnsServiceFQDN)) && rdLen >= 6 {
				port := int(binary.BigEndian.Uint16(pkt[rdataOff+4 : rdataOff+6]))
				if target, _, err := readDNSName(pkt, rdataOff+6); err == nil {
					msg.SRVPort = port
					msg.SRVTarget = target
				}
			}
		case dnsTypeTXT:
			if strings.HasSuffix(strings.ToLower(name), strings.ToLower(mdnsServiceFQDN)) {
				pos := rdataOff
				for pos < rdataEnd {
					slen := int(pkt[pos])
					pos++
					if pos+slen > rdataEnd {
						break
					}
					item := string(pkt[pos : pos+slen])
					if k, v, ok := strings.Cut(item, "="); ok {
						msg.TXT[k] = v
					}
					pos += slen
				}
			}
		case dnsTypeA:
			if rdLen == net.IPv4len {
				ip := make(net.IP, net.IPv4len)
				copy(ip, pkt[rdataOff:rdataOff+4])
				msg.HostIPv4s[strings.ToLower(name)] = ip
			}
		}

		off = rdataEnd
	}

	return msg, nil
}

func readDNSName(pkt []byte, offset int) (string, int, error) {
	if offset < 0 || offset >= len(pkt) {
		return "", offset, errors.New("dns name offset out of bounds")
	}
	var labels []string
	cur := offset
	nextAfterFirstPtr := -1
	jumped := false

	for jumps := 0; jumps < 8; jumps++ {
		for {
			if cur >= len(pkt) {
				return "", offset, errors.New("unexpected end of dns name")
			}
			length := int(pkt[cur])
			if length == 0 {
				cur++
				if !jumped {
					nextAfterFirstPtr = cur
				}
				if len(labels) == 0 {
					return ".", nextAfterFirstPtr, nil
				}
				return strings.Join(labels, ".") + ".", nextAfterFirstPtr, nil
			}
			if (length & 0xC0) == 0xC0 {
				if cur+1 >= len(pkt) {
					return "", offset, errors.New("truncated dns pointer")
				}
				ptr := int(binary.BigEndian.Uint16(pkt[cur:cur+2]) & 0x3FFF)
				if !jumped {
					nextAfterFirstPtr = cur + 2
					jumped = true
				}
				cur = ptr
				break
			}
			if (length & 0xC0) != 0 {
				return "", offset, errors.New("invalid dns label flags")
			}
			cur++
			if cur+length > len(pkt) {
				return "", offset, errors.New("truncated dns label")
			}
			labels = append(labels, string(pkt[cur:cur+length]))
			cur += length
		}
	}
	return "", offset, errors.New("too many dns compression jumps")
}

func sanitizeMDNSLabel(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-', r == '_', r == '.':
			b.WriteByte('-')
		}
		if b.Len() >= 63 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}

type mdnsSocket struct {
	conn net.PacketConn
	addr *net.UDPAddr
}

func openMDNSSocket(ctx context.Context) (*mdnsSocket, error) {
	lc := net.ListenConfig{
		Control: reusePortUDPControl,
	}
	pc, err := lc.ListenPacket(ctx, "udp4", fmt.Sprintf("0.0.0.0:%d", mdnsPort))
	if err != nil {
		return nil, err
	}

	mcastIP := net.ParseIP(mdnsMulticastIP).To4()
	if ifaces, ifErr := net.Interfaces(); ifErr == nil {
		joined := 0
		for i := range ifaces {
			iface := &ifaces[i]
			if (iface.Flags&net.FlagUp) == 0 || (iface.Flags&net.FlagMulticast) == 0 || (iface.Flags&net.FlagLoopback) != 0 {
				continue
			}
			if firstInterfaceIPv4(iface) == nil {
				continue
			}
			if jErr := joinIPv4Multicast(pc, mcastIP, iface); jErr == nil {
				joined++
			}
		}
		if joined == 0 {
			_ = joinIPv4Multicast(pc, mcastIP, nil)
		}
	}

	return &mdnsSocket{
		conn: pc,
		addr: &net.UDPAddr{IP: mcastIP, Port: mdnsPort},
	}, nil
}

func (s *DiscoveryService) startMDNS(ctx context.Context, wg *sync.WaitGroup) bool {
	sock, err := openMDNSSocket(ctx)
	if err != nil {
		s.logf("mDNS responder disabled (%v)", err)
		return false
	}

	s.mu.Lock()
	s.mdnsSock = sock
	s.mu.Unlock()

	wg.Add(1)
	go func() {
		defer wg.Done()
		buf := make([]byte, 4096)
		for {
			_ = sock.conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			n, src, readErr := sock.conn.ReadFrom(buf)
			if readErr != nil {
				if ctx.Err() != nil {
					return
				}
				var netErr net.Error
				if errors.As(readErr, &netErr) && netErr.Timeout() {
					continue
				}
				return
			}
			s.handleMDNSPacket(ctx, buf[:n], src)
		}
	}()

	return true
}

func (s *DiscoveryService) sendMDNSAnnounce(ctx context.Context) {
	s.mu.RLock()
	sock := s.mdnsSock
	s.mu.RUnlock()
	if sock == nil || s.httpPort <= 0 {
		return
	}

	mcps, skills, roles, memories, pluginsCount := 0, 0, 0, 0, 0
	if s.cfg.StatsFunc != nil {
		mcps, skills, roles, memories = s.cfg.StatsFunc(ctx)
	}
	if s.cfg.PluginCountFunc != nil {
		pluginsCount = s.cfg.PluginCountFunc(ctx)
	}

	var ips []net.IP
	for _, sIP := range activeNonLoopbackIPv4s() {
		if ip := net.ParseIP(sIP); ip != nil {
			ips = append(ips, ip)
		}
	}
	if len(ips) == 0 {
		return
	}

	ann := mdnsAnnouncement{
		InstanceLabel: sanitizeMDNSLabel(s.nodeName + "-" + s.nodeID),
		HostFQDN:      sanitizeMDNSLabel(s.nodeName+"-"+s.nodeID) + ".local.",
		Port:          s.httpPort,
		IPv4s:         ips,
		TXT: []string{
			"proto=" + DiscoveryProtocol,
			"node_id=" + s.nodeID,
			"node_name=" + s.nodeName,
			"ver=" + s.version,
			fmt.Sprintf("auth=%d", boolToInt(s.cfg.AuthRequired)),
			fmt.Sprintf("mcps=%d", mcps),
			fmt.Sprintf("skills=%d", skills),
			fmt.Sprintf("roles=%d", roles),
			fmt.Sprintf("memories=%d", memories),
			fmt.Sprintf("plugins=%d", pluginsCount),
		},
	}

	pkt := encodeMDNSAnnouncement(ann)
	_, _ = sock.conn.WriteTo(pkt, sock.addr)
}

func (s *DiscoveryService) sendMDNSQuery() {
	s.mu.RLock()
	sock := s.mdnsSock
	s.mu.RUnlock()
	if sock == nil {
		return
	}
	_, _ = sock.conn.WriteTo(encodeMDNSQuery(), sock.addr)
}

func (s *DiscoveryService) handleMDNSPacket(ctx context.Context, raw []byte, src net.Addr) {
	msg, err := decodeMDNSPacket(raw)
	if err != nil {
		return
	}
	if msg.IsQuery && msg.HasPITAQuery {
		s.sendMDNSAnnounce(ctx)
	}
	if !msg.IsResponse || msg.TXT["proto"] != DiscoveryProtocol {
		return
	}
	nodeID := strings.TrimSpace(msg.TXT["node_id"])
	if nodeID == "" || nodeID == s.nodeID || msg.SRVPort <= 0 || msg.SRVPort > 65535 {
		return
	}

	srcIP := extractUDPAddrIP(src)
	if aIP, ok := msg.HostIPv4s[strings.ToLower(msg.SRVTarget)]; ok && aIP != nil && aIP.To4() != nil {
		if srcIP == "" || net.ParseIP(srcIP).IsUnspecified() {
			srcIP = aIP.To4().String()
		}
	}
	if srcIP == "" {
		return
	}

	mcps, _ := strconv.Atoi(msg.TXT["mcps"])
	skills, _ := strconv.Atoi(msg.TXT["skills"])
	roles, _ := strconv.Atoi(msg.TXT["roles"])
	memories, _ := strconv.Atoi(msg.TXT["memories"])
	pluginsCount, _ := strconv.Atoi(msg.TXT["plugins"])

	beacon := lanBeacon{
		Proto:        DiscoveryProtocol,
		Type:         "announce",
		NodeID:       nodeID,
		NodeName:     strings.TrimSpace(msg.TXT["node_name"]),
		Version:      strings.TrimSpace(msg.TXT["ver"]),
		HTTPPort:     msg.SRVPort,
		AuthRequired: msg.TXT["auth"] == "1",
		MCPCount:     mcps,
		SkillCount:   skills,
		RoleCount:    roles,
		MemoryCount:  memories,
		PluginCount:  pluginsCount,
		SentAt:       time.Now().UTC(),
	}
	s.upsertDiscoveredPeer(beacon, srcIP, "mdns")
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
