package network

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zer0touch/mcp-pita/internal/models"
)

const (
	// DefaultDiscoveryPort is the default UDP port used for LAN peer discovery beacons.
	DefaultDiscoveryPort = 8421
	// DefaultMulticastGroup is the site-local IPv4 multicast group used by MCP PITA LAN discovery.
	DefaultMulticastGroup = "239.255.74.82"
	// DiscoveryProtocol identifies compatible LAN beacon payloads.
	DiscoveryProtocol = "mcp-pita-lan/1"
	// DefaultAnnounceInterval is how often a running host broadcasts its presence beacon.
	DefaultAnnounceInterval = 15 * time.Second
	// DefaultPeerTTL is how long a silent peer remains listed before expiring.
	DefaultPeerTTL = 45 * time.Second
)

type lanBeacon struct {
	Proto        string    `json:"proto"`
	Type         string    `json:"type"` // "announce" | "probe" | "bye"
	NodeID       string    `json:"node_id"`
	NodeName     string    `json:"node_name"`
	Version      string    `json:"version,omitempty"`
	HTTPPort     int       `json:"http_port"`
	URLs         []string  `json:"urls,omitempty"`
	AuthRequired bool      `json:"auth_required"`
	MCPCount     int       `json:"mcp_count"`
	SkillCount   int       `json:"skill_count"`
	RoleCount    int       `json:"role_count"`
	MemoryCount  int       `json:"memory_count"`
	PluginCount  int       `json:"plugin_count,omitempty"`
	SentAt       time.Time `json:"sent_at"`
}

// DiscoveryConfig configures UDP LAN multicast/broadcast + mDNS peer discovery.
type DiscoveryConfig struct {
	NodeID           string
	NodeName         string
	Version          string
	BindAddr         string
	HTTPPort         int
	ShareURLs        []string
	AuthRequired     bool
	StatsFunc        func(ctx context.Context) (mcps, skills, roles, memories int)
	PluginCountFunc  func(ctx context.Context) int
	DiscoveryPort    int
	MulticastGroup   string
	ListenAddr       string   // Optional override (e.g. "127.0.0.1:0" for hermetic tests)
	PeerAddresses    []string // Optional explicit UDP targets (e.g. loopback peer addrs in tests)
	DisableMulticast bool
	DisableBroadcast bool
	DisableMDNS      bool
	AnnounceInterval time.Duration
	PeerTTL          time.Duration
	OnPeerDiscovered func(peer models.DiscoveredPeer)
	OnPeerExpired    func(nodeID string)
	Logger           func(format string, args ...any)
}

// DiscoveryService advertises the local mcp-pita host and discovers peers on the LAN.
type DiscoveryService struct {
	cfg      DiscoveryConfig
	nodeID   string
	nodeName string
	version  string
	httpPort int
	mcastIP  net.IP

	mu          sync.RWMutex
	running     bool
	mdnsActive  bool
	conn        net.PacketConn
	mdnsSock    *mdnsSocket
	cancel      context.CancelFunc
	wg          sync.WaitGroup
	peers       map[string]models.DiscoveredPeer
	peerUDP     map[string]*net.UDPAddr
	discoveredC []func(models.DiscoveredPeer)
}

// NewDiscoveryService constructs a LAN DiscoveryService from cfg.
func NewDiscoveryService(cfg DiscoveryConfig) *DiscoveryService {
	nodeID := strings.TrimSpace(cfg.NodeID)
	if nodeID == "" {
		nodeID = generateNodeID()
	}
	nodeName := strings.TrimSpace(cfg.NodeName)
	if nodeName == "" {
		if host, err := os.Hostname(); err == nil && strings.TrimSpace(host) != "" {
			nodeName = host
		} else {
			nodeName = "mcp-pita"
		}
	}
	version := strings.TrimSpace(cfg.Version)
	if version == "" {
		version = "dev"
	}
	if cfg.DiscoveryPort <= 0 {
		cfg.DiscoveryPort = DefaultDiscoveryPort
	}
	if strings.TrimSpace(cfg.MulticastGroup) == "" {
		cfg.MulticastGroup = DefaultMulticastGroup
	}
	if cfg.AnnounceInterval <= 0 {
		cfg.AnnounceInterval = DefaultAnnounceInterval
	}
	if cfg.PeerTTL <= 0 {
		cfg.PeerTTL = DefaultPeerTTL
	}

	httpPort := cfg.HTTPPort
	if httpPort <= 0 && strings.TrimSpace(cfg.BindAddr) != "" {
		if _, pStr, ok := splitBindHostPort(strings.TrimSpace(cfg.BindAddr)); ok {
			if p, err := strconv.Atoi(pStr); err == nil && p > 0 {
				httpPort = p
			}
		}
	}
	shareURLs := append([]string(nil), cfg.ShareURLs...)
	if len(shareURLs) == 0 && strings.TrimSpace(cfg.BindAddr) != "" {
		shareURLs = LocalShareURLs(cfg.BindAddr)
	}
	cfg.ShareURLs = shareURLs

	mcastIP := net.ParseIP(strings.TrimSpace(cfg.MulticastGroup)).To4()
	if mcastIP == nil {
		mcastIP = net.ParseIP(DefaultMulticastGroup).To4()
	}

	svc := &DiscoveryService{
		cfg:      cfg,
		nodeID:   nodeID,
		nodeName: nodeName,
		version:  version,
		httpPort: httpPort,
		mcastIP:  mcastIP,
		peers:    make(map[string]models.DiscoveredPeer),
		peerUDP:  make(map[string]*net.UDPAddr),
	}
	if cfg.OnPeerDiscovered != nil {
		svc.discoveredC = append(svc.discoveredC, cfg.OnPeerDiscovered)
	}
	return svc
}

// NodeID returns the local ephemeral node identifier used to filter self beacons.
func (s *DiscoveryService) NodeID() string {
	return s.nodeID
}

// RegisterPeerListener appends an additional callback invoked when a new peer is discovered or updated.
func (s *DiscoveryService) RegisterPeerListener(fn func(models.DiscoveredPeer)) {
	if fn == nil {
		return
	}
	s.mu.Lock()
	s.discoveredC = append(s.discoveredC, fn)
	s.mu.Unlock()
}

// LocalUDPAddr returns the bound UDP socket address when started.
func (s *DiscoveryService) LocalUDPAddr() string {
	s.mu.RLock()
	conn := s.conn
	s.mu.RUnlock()
	if conn == nil {
		return ""
	}
	return conn.LocalAddr().String()
}

// Start binds the LAN discovery UDP socket (+ optional mDNS responder) and starts background loops.
func (s *DiscoveryService) Start(parent context.Context) error {
	if parent == nil {
		parent = context.Background()
	}

	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return nil
	}

	listenAddr := strings.TrimSpace(s.cfg.ListenAddr)
	if listenAddr == "" {
		listenAddr = fmt.Sprintf("0.0.0.0:%d", s.cfg.DiscoveryPort)
	}
	lc := net.ListenConfig{
		Control: reusePortUDPControl,
	}
	pc, err := lc.ListenPacket(parent, "udp4", listenAddr)
	if err != nil {
		s.mu.Unlock()
		return fmt.Errorf("listen udp4 discovery on %s: %w", listenAddr, err)
	}

	if !s.cfg.DisableMulticast && s.mcastIP != nil {
		s.joinMulticastGroups(pc)
	}

	runCtx, cancel := context.WithCancel(parent)
	s.conn = pc
	s.cancel = cancel
	s.running = true
	s.mu.Unlock()

	if !s.cfg.DisableMDNS {
		if active := s.startMDNS(runCtx, &s.wg); active {
			s.mu.Lock()
			s.mdnsActive = true
			s.mu.Unlock()
		}
	}

	s.wg.Add(2)
	go s.readLoop(runCtx, pc)
	go s.announceLoop(runCtx)

	// Immediately announce ourselves and probe existing peers.
	s.sendAnnounce(runCtx, nil)
	_ = s.Probe(runCtx)
	return nil
}

// Stop sends a goodbye beacon, closes UDP/mDNS sockets, and waits for background goroutines to exit.
func (s *DiscoveryService) Stop() error {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return nil
	}
	s.running = false
	cancel := s.cancel
	conn := s.conn
	mdnsSock := s.mdnsSock
	s.conn = nil
	s.mdnsSock = nil
	s.mdnsActive = false
	s.mu.Unlock()

	if conn != nil {
		s.sendBye(conn)
	}
	if cancel != nil {
		cancel()
	}
	if conn != nil {
		_ = conn.Close()
	}
	if mdnsSock != nil && mdnsSock.conn != nil {
		_ = mdnsSock.conn.Close()
	}
	s.wg.Wait()
	return nil
}

// Probe broadcasts an active discovery probe on the LAN (multicast, subnet broadcast, explicit targets, and mDNS).
func (s *DiscoveryService) Probe(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	s.mu.RLock()
	conn := s.conn
	s.mu.RUnlock()
	if conn == nil {
		return errors.New("discovery service is not running")
	}

	pkt := s.buildBeacon(ctx, "probe")
	raw, err := json.Marshal(pkt)
	if err != nil {
		return err
	}
	s.sendToTargets(conn, raw)
	if !s.cfg.DisableMDNS {
		s.sendMDNSQuery()
	}
	return nil
}

// BroadcastNow immediately announces local presence and catalogue counts over UDP and mDNS.
func (s *DiscoveryService) BroadcastNow(ctx context.Context) {
	if s == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	s.mu.RLock()
	running := s.running
	s.mu.RUnlock()
	if !running {
		return
	}
	s.sendAnnounce(ctx, nil)
	if !s.cfg.DisableMDNS {
		s.sendMDNSAnnounce(ctx)
	}
}

// Scan sends an active probe, waits up to timeout for peers to respond, and returns the live peer list.
func (s *DiscoveryService) Scan(ctx context.Context, timeout time.Duration) ([]models.DiscoveredPeer, error) {
	if timeout <= 0 {
		timeout = 1500 * time.Millisecond
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := s.Probe(ctx); err != nil {
		return nil, err
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
	return s.Peers(), nil
}

// Peers returns all currently live discovered peers sorted deterministically by NodeName, then NodeID.
func (s *DiscoveryService) Peers() []models.DiscoveredPeer {
	s.mu.RLock()
	out := make([]models.DiscoveredPeer, 0, len(s.peers))
	for _, p := range s.peers {
		out = append(out, p)
	}
	s.mu.RUnlock()

	sort.Slice(out, func(i, j int) bool {
		if out[i].NodeName == out[j].NodeName {
			return out[i].NodeID < out[j].NodeID
		}
		return out[i].NodeName < out[j].NodeName
	})
	return out
}

// Status returns a snapshot of the LAN discovery configuration and discovered peers.
func (s *DiscoveryService) Status() models.MeshStatus {
	s.mu.RLock()
	enabled := s.running
	mdns := s.mdnsActive
	s.mu.RUnlock()

	mcast := ""
	if !s.cfg.DisableMulticast && s.mcastIP != nil {
		mcast = s.mcastIP.String()
	}
	return models.MeshStatus{
		Enabled:         enabled,
		NodeID:          s.nodeID,
		NodeName:        s.nodeName,
		DiscoveryPort:   s.cfg.DiscoveryPort,
		MulticastGroup:  mcast,
		MDNSEnabled:     mdns,
		DiscoveredPeers: s.Peers(),
	}
}

// UpdatePeerSyncStatus annotates a discovered peer with its latest mesh sync result.
func (s *DiscoveryService) UpdatePeerSyncStatus(nodeID string, syncedAt time.Time, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.peers[nodeID]
	if !ok {
		return
	}
	ts := syncedAt.UTC()
	p.LastSyncAt = &ts
	p.LastSyncStatus = status
	s.peers[nodeID] = p
}

// DiscoverOnce runs a bounded one-shot LAN discovery probe (useful for CLI commands)
// without leaving a long-running background server active.
func DiscoverOnce(ctx context.Context, cfg DiscoveryConfig, timeout time.Duration) ([]models.DiscoveredPeer, error) {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	if ctx == nil {
		ctx = context.Background()
	}

	if strings.TrimSpace(cfg.ListenAddr) == "" {
		cfg.ListenAddr = "0.0.0.0:0"
	}
	cfg.BindAddr = ""
	cfg.HTTPPort = 0

	svc := NewDiscoveryService(cfg)
	if err := svc.Start(ctx); err != nil {
		return nil, err
	}
	defer func() { _ = svc.Stop() }()

	half := timeout / 2
	if half > 100*time.Millisecond {
		t1 := time.NewTimer(half)
		select {
		case <-ctx.Done():
			t1.Stop()
			return svc.Peers(), nil
		case <-t1.C:
			_ = svc.Probe(ctx)
		}
		t2 := time.NewTimer(timeout - half)
		defer t2.Stop()
		select {
		case <-ctx.Done():
		case <-t2.C:
		}
	} else {
		t := time.NewTimer(timeout)
		defer t.Stop()
		select {
		case <-ctx.Done():
		case <-t.C:
		}
	}
	return svc.Peers(), nil
}

func (s *DiscoveryService) joinMulticastGroups(pc net.PacketConn) {
	ifaces, err := net.Interfaces()
	if err != nil {
		_ = joinIPv4Multicast(pc, s.mcastIP, nil)
		return
	}
	joined := 0
	for i := range ifaces {
		iface := &ifaces[i]
		if (iface.Flags&net.FlagUp) == 0 || (iface.Flags&net.FlagMulticast) == 0 || (iface.Flags&net.FlagLoopback) != 0 {
			continue
		}
		if firstInterfaceIPv4(iface) == nil {
			continue
		}
		if err := joinIPv4Multicast(pc, s.mcastIP, iface); err == nil {
			joined++
		}
	}
	if joined == 0 {
		_ = joinIPv4Multicast(pc, s.mcastIP, nil)
	}
}

func (s *DiscoveryService) readLoop(ctx context.Context, pc net.PacketConn) {
	defer s.wg.Done()
	buf := make([]byte, 4096)
	for {
		_ = pc.SetReadDeadline(time.Now().Add(time.Second))
		n, src, err := pc.ReadFrom(buf)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				continue
			}
			return
		}
		s.handleUDPPacket(ctx, buf[:n], src)
	}
}

func (s *DiscoveryService) announceLoop(ctx context.Context) {
	defer s.wg.Done()
	interval := s.cfg.AnnounceInterval
	reapEvery := interval / 2
	if reapEvery > 5*time.Second {
		reapEvery = 5 * time.Second
	}
	if reapEvery < 50*time.Millisecond {
		reapEvery = 50 * time.Millisecond
	}

	announceTicker := time.NewTicker(interval)
	reapTicker := time.NewTicker(reapEvery)
	defer announceTicker.Stop()
	defer reapTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-announceTicker.C:
			s.sendAnnounce(ctx, nil)
			if !s.cfg.DisableMDNS {
				s.sendMDNSAnnounce(ctx)
			}
		case <-reapTicker.C:
			s.expireStalePeers()
		}
	}
}

func (s *DiscoveryService) handleUDPPacket(ctx context.Context, raw []byte, src net.Addr) {
	if len(raw) == 0 || raw[0] != '{' {
		return
	}
	var pkt lanBeacon
	if err := json.Unmarshal(raw, &pkt); err != nil {
		return
	}
	if pkt.Proto != DiscoveryProtocol || pkt.NodeID == "" || pkt.NodeID == s.nodeID {
		return
	}

	switch pkt.Type {
	case "probe":
		if s.httpPort > 0 {
			s.sendAnnounce(ctx, src)
		}
	case "announce":
		if pkt.HTTPPort <= 0 || pkt.HTTPPort > 65535 {
			return
		}
		srcIP := extractUDPAddrIP(src)
		if srcIP == "" {
			return
		}
		if udpAddr, ok := src.(*net.UDPAddr); ok && udpAddr != nil {
			s.mu.Lock()
			s.peerUDP[pkt.NodeID] = udpAddr
			s.mu.Unlock()
		}
		s.upsertDiscoveredPeer(pkt, srcIP, "udp-lan")
	case "bye":
		s.removeDiscoveredPeer(pkt.NodeID)
	}
}

func (s *DiscoveryService) upsertDiscoveredPeer(pkt lanBeacon, srcIP, method string) {
	primaryURL := "http://" + net.JoinHostPort(srcIP, strconv.Itoa(pkt.HTTPPort))
	cleanURLs := sanitizeBeaconURLs(pkt.URLs, srcIP, pkt.HTTPPort, primaryURL)

	now := time.Now().UTC()
	var listeners []func(models.DiscoveredPeer)
	var peerOut models.DiscoveredPeer

	s.mu.Lock()
	existing, exists := s.peers[pkt.NodeID]
	firstSeen := now
	if exists && !existing.FirstSeenAt.IsZero() {
		firstSeen = existing.FirstSeenAt
	}
	mergedMethod := mergeDiscoveryMethod(existing.DiscoveryMethod, method)

	nodeName := strings.TrimSpace(pkt.NodeName)
	if nodeName == "" {
		nodeName = existing.NodeName
	}
	if nodeName == "" {
		nodeName = srcIP
	}

	peerOut = models.DiscoveredPeer{
		NodeID:          pkt.NodeID,
		NodeName:        nodeName,
		Version:         pkt.Version,
		URL:             primaryURL,
		URLs:            cleanURLs,
		IP:              srcIP,
		Port:            pkt.HTTPPort,
		AuthRequired:    pkt.AuthRequired,
		MCPCount:        pkt.MCPCount,
		SkillCount:      pkt.SkillCount,
		RoleCount:       pkt.RoleCount,
		MemoryCount:     pkt.MemoryCount,
		PluginCount:     pkt.PluginCount,
		DiscoveryMethod: mergedMethod,
		FirstSeenAt:     firstSeen,
		LastSeenAt:      now,
		SavedPeer:       existing.SavedPeer,
		LastSyncAt:      existing.LastSyncAt,
		LastSyncStatus:  existing.LastSyncStatus,
	}
	s.peers[pkt.NodeID] = peerOut
	listeners = append([]func(models.DiscoveredPeer){}, s.discoveredC...)
	s.mu.Unlock()

	countsChanged := exists && (existing.MCPCount != peerOut.MCPCount ||
		existing.SkillCount != peerOut.SkillCount ||
		existing.RoleCount != peerOut.RoleCount ||
		existing.MemoryCount != peerOut.MemoryCount ||
		existing.PluginCount != peerOut.PluginCount)
	if !exists || existing.URL != peerOut.URL || countsChanged {
		for _, fn := range listeners {
			fn(peerOut)
		}
	}
}

func (s *DiscoveryService) removeDiscoveredPeer(nodeID string) {
	s.mu.Lock()
	_, exists := s.peers[nodeID]
	if exists {
		delete(s.peers, nodeID)
	}
	delete(s.peerUDP, nodeID)
	cb := s.cfg.OnPeerExpired
	s.mu.Unlock()
	if exists && cb != nil {
		cb(nodeID)
	}
}

func (s *DiscoveryService) expireStalePeers() {
	cutoff := time.Now().UTC().Add(-s.cfg.PeerTTL)
	var expired []string

	s.mu.Lock()
	for id, p := range s.peers {
		if p.LastSeenAt.Before(cutoff) {
			delete(s.peers, id)
			delete(s.peerUDP, id)
			expired = append(expired, id)
		}
	}
	cb := s.cfg.OnPeerExpired
	s.mu.Unlock()

	if cb != nil {
		for _, id := range expired {
			cb(id)
		}
	}
}

func (s *DiscoveryService) buildBeacon(ctx context.Context, msgType string) lanBeacon {
	mcps, skills, roles, memories, pluginsCount := 0, 0, 0, 0, 0
	if msgType == "announce" {
		if s.cfg.StatsFunc != nil {
			mcps, skills, roles, memories = s.cfg.StatsFunc(ctx)
		}
		if s.cfg.PluginCountFunc != nil {
			pluginsCount = s.cfg.PluginCountFunc(ctx)
		}
	}
	return lanBeacon{
		Proto:        DiscoveryProtocol,
		Type:         msgType,
		NodeID:       s.nodeID,
		NodeName:     s.nodeName,
		Version:      s.version,
		HTTPPort:     s.httpPort,
		URLs:         s.cfg.ShareURLs,
		AuthRequired: s.cfg.AuthRequired,
		MCPCount:     mcps,
		SkillCount:   skills,
		RoleCount:    roles,
		MemoryCount:  memories,
		PluginCount:  pluginsCount,
		SentAt:       time.Now().UTC(),
	}
}

func (s *DiscoveryService) sendAnnounce(ctx context.Context, dst net.Addr) {
	if s.httpPort <= 0 {
		return
	}
	s.mu.RLock()
	conn := s.conn
	s.mu.RUnlock()
	if conn == nil {
		return
	}

	raw, err := json.Marshal(s.buildBeacon(ctx, "announce"))
	if err != nil {
		return
	}
	if dst != nil {
		_, _ = conn.WriteTo(raw, dst)
		return
	}
	s.sendToTargets(conn, raw)
	s.mu.RLock()
	extra := make([]*net.UDPAddr, 0, len(s.peerUDP))
	for _, addr := range s.peerUDP {
		if addr != nil {
			extra = append(extra, addr)
		}
	}
	s.mu.RUnlock()
	for _, addr := range extra {
		_, _ = conn.WriteTo(raw, addr)
	}
}

func (s *DiscoveryService) sendBye(conn net.PacketConn) {
	if conn == nil || s.httpPort <= 0 {
		return
	}
	raw, err := json.Marshal(lanBeacon{
		Proto:    DiscoveryProtocol,
		Type:     "bye",
		NodeID:   s.nodeID,
		NodeName: s.nodeName,
		HTTPPort: s.httpPort,
		SentAt:   time.Now().UTC(),
	})
	if err != nil {
		return
	}
	s.sendToTargets(conn, raw)
	s.mu.RLock()
	extra := make([]*net.UDPAddr, 0, len(s.peerUDP))
	for _, addr := range s.peerUDP {
		if addr != nil {
			extra = append(extra, addr)
		}
	}
	s.mu.RUnlock()
	for _, addr := range extra {
		_, _ = conn.WriteTo(raw, addr)
	}
}

func (s *DiscoveryService) sendToTargets(conn net.PacketConn, raw []byte) {
	port := s.cfg.DiscoveryPort
	seen := make(map[string]bool)

	sendAddr := func(addr *net.UDPAddr) {
		if addr == nil {
			return
		}
		key := addr.String()
		if seen[key] {
			return
		}
		seen[key] = true
		_, _ = conn.WriteTo(raw, addr)
	}

	if !s.cfg.DisableMulticast && s.mcastIP != nil {
		sendAddr(&net.UDPAddr{IP: s.mcastIP, Port: port})
	}
	if !s.cfg.DisableBroadcast {
		for _, bcast := range ActiveIPv4Broadcasts() {
			sendAddr(&net.UDPAddr{IP: bcast, Port: port})
		}
		sendAddr(&net.UDPAddr{IP: net.IPv4bcast, Port: port})
	}
	for _, target := range s.cfg.PeerAddresses {
		if udpAddr, err := net.ResolveUDPAddr("udp4", strings.TrimSpace(target)); err == nil {
			sendAddr(udpAddr)
		}
	}
}

func (s *DiscoveryService) logf(format string, args ...any) {
	if s.cfg.Logger != nil {
		s.cfg.Logger(format, args...)
	}
}

func extractUDPAddrIP(addr net.Addr) string {
	if addr == nil {
		return ""
	}
	if udp, ok := addr.(*net.UDPAddr); ok && udp.IP != nil {
		if ip4 := udp.IP.To4(); ip4 != nil {
			return ip4.String()
		}
		return udp.IP.String()
	}
	h, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return ""
	}
	ip := net.ParseIP(strings.Trim(h, "[]"))
	if ip == nil {
		return ""
	}
	if ip4 := ip.To4(); ip4 != nil {
		return ip4.String()
	}
	return ip.String()
}

// sanitizeBeaconURLs keeps the primary URL first and only includes valid http:// URLs matching
// non-loopback LAN IPs (or the verified sender IP) to prevent spoofing redirects.
func sanitizeBeaconURLs(advertised []string, srcIP string, port int, primaryURL string) []string {
	out := []string{primaryURL}
	seen := map[string]bool{primaryURL: true}
	portStr := strconv.Itoa(port)

	for _, raw := range advertised {
		u, err := url.Parse(strings.TrimRight(strings.TrimSpace(raw), "/"))
		if err != nil || u.Scheme != "http" || u.Port() != portStr {
			continue
		}
		ip := net.ParseIP(u.Hostname())
		if ip == nil || ip.IsUnspecified() {
			continue
		}
		if ip.IsLoopback() && srcIP != "127.0.0.1" && srcIP != "::1" {
			continue
		}
		clean := "http://" + u.Host
		if !seen[clean] {
			seen[clean] = true
			out = append(out, clean)
		}
	}
	return out
}

func mergeDiscoveryMethod(existing, incoming string) string {
	switch {
	case existing == "", existing == incoming:
		return incoming
	case existing == "udp-lan+mdns" || incoming == "udp-lan+mdns":
		return "udp-lan+mdns"
	default:
		return "udp-lan+mdns"
	}
}

func generateNodeID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("node-%d", time.Now().UnixNano())
}
