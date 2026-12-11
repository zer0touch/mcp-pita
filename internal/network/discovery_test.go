package network

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/zer0touch/mcp-pita/internal/models"
)

func TestMDNSEncodeDecodeRoundTripAndMalformedPackets(t *testing.T) {
	query := encodeMDNSQuery()
	qMsg, err := decodeMDNSPacket(query)
	if err != nil {
		t.Fatalf("decodeMDNSQuery error = %v", err)
	}
	if !qMsg.IsQuery || !qMsg.HasPITAQuery || qMsg.IsResponse {
		t.Fatalf("unexpected decoded query flags: %+v", qMsg)
	}

	ann := mdnsAnnouncement{
		InstanceLabel: "studio.mac-1234",
		HostFQDN:      "studio-mac-1234.local.",
		Port:          8420,
		IPv4s:         []net.IP{net.ParseIP("192.168.1.42"), net.ParseIP("127.0.0.1")},
		TXT: []string{
			"proto=" + DiscoveryProtocol,
			"node_id=abc123",
			"node_name=studio-mac",
			"ver=2.0.0",
			"auth=1",
			"mcps=4",
			"skills=7",
			"roles=2",
			"memories=9",
		},
	}
	raw := encodeMDNSAnnouncement(ann)
	respMsg, err := decodeMDNSPacket(raw)
	if err != nil {
		t.Fatalf("decodeMDNSPacket response error = %v", err)
	}
	if !respMsg.IsResponse || respMsg.SRVPort != 8420 || respMsg.SRVTarget != "studio-mac-1234.local." {
		t.Fatalf("unexpected decoded response: %+v", respMsg)
	}
	if respMsg.TXT["node_id"] != "abc123" || respMsg.TXT["skills"] != "7" || respMsg.TXT["auth"] != "1" {
		t.Fatalf("unexpected TXT map: %+v", respMsg.TXT)
	}
	gotIP := respMsg.HostIPv4s["studio-mac-1234.local."]
	if gotIP == nil || gotIP.String() != "192.168.1.42" {
		t.Fatalf("expected 192.168.1.42 A record, got %v (all=%v)", gotIP, respMsg.HostIPv4s)
	}

	// Malformed / short / cyclic pointer packets must fail cleanly without panicking or hanging.
	badPackets := [][]byte{
		nil,
		{0, 1, 2},
		// Compression loop: QDCOUNT=1, pointer at offset 12 pointing back to offset 12.
		{0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0xC0, 0x0C, 0, 12, 0, 1},
		// Out-of-bounds label length
		{0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 50, 'a', 'b'},
	}
	for i, pkt := range badPackets {
		if _, err := decodeMDNSPacket(pkt); err == nil {
			t.Fatalf("bad packet %d unexpectedly succeeded", i)
		}
	}
}

func TestDiscoveryServiceLoopbackPeerExchange(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var (
		mu         sync.Mutex
		discovered []models.DiscoveredPeer
		expired    []string
	)

	nodeB := NewDiscoveryService(DiscoveryConfig{
		NodeID:           "node-b-002",
		NodeName:         "beta-host",
		Version:          "2.1.0",
		HTTPPort:         18422,
		AuthRequired:     true,
		ListenAddr:       "127.0.0.1:0",
		DisableMulticast: true,
		DisableBroadcast: true,
		DisableMDNS:      true,
		AnnounceInterval: 200 * time.Millisecond,
		PeerTTL:          5 * time.Second,
		StatsFunc: func(context.Context) (int, int, int, int) {
			return 3, 5, 1, 8
		},
	})
	if err := nodeB.Start(ctx); err != nil {
		t.Fatalf("nodeB.Start error = %v", err)
	}
	defer func() { _ = nodeB.Stop() }()

	nodeA := NewDiscoveryService(DiscoveryConfig{
		NodeID:           "node-a-001",
		NodeName:         "alpha-host",
		Version:          "2.1.0",
		HTTPPort:         18421,
		AuthRequired:     false,
		ListenAddr:       "127.0.0.1:0",
		PeerAddresses:    []string{nodeB.LocalUDPAddr()},
		DisableMulticast: true,
		DisableBroadcast: true,
		DisableMDNS:      true,
		AnnounceInterval: 200 * time.Millisecond,
		PeerTTL:          5 * time.Second,
		StatsFunc: func(context.Context) (int, int, int, int) {
			return 2, 4, 3, 6
		},
		OnPeerDiscovered: func(p models.DiscoveredPeer) {
			mu.Lock()
			discovered = append(discovered, p)
			mu.Unlock()
		},
		OnPeerExpired: func(id string) {
			mu.Lock()
			expired = append(expired, id)
			mu.Unlock()
		},
	})
	if err := nodeA.Start(ctx); err != nil {
		t.Fatalf("nodeA.Start error = %v", err)
	}
	defer func() { _ = nodeA.Stop() }()

	// Poll briefly for bidirectional discovery over loopback UDP.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if len(nodeA.Peers()) == 1 && len(nodeB.Peers()) == 1 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	peersA := nodeA.Peers()
	if len(peersA) != 1 {
		t.Fatalf("expected nodeA to discover 1 peer, got %d (%+v)", len(peersA), peersA)
	}
	if peersA[0].NodeID != "node-b-002" || peersA[0].NodeName != "beta-host" || peersA[0].URL != "http://127.0.0.1:18422" || !peersA[0].AuthRequired || peersA[0].SkillCount != 5 {
		t.Fatalf("unexpected peer discovered by nodeA: %+v", peersA[0])
	}

	peersB := nodeB.Peers()
	if len(peersB) != 1 || peersB[0].NodeID != "node-a-001" || peersB[0].URL != "http://127.0.0.1:18421" || peersB[0].RoleCount != 3 {
		t.Fatalf("unexpected peer discovered by nodeB: %+v", peersB)
	}

	// Self-filtering verification.
	for _, p := range peersA {
		if p.NodeID == nodeA.NodeID() {
			t.Fatal("nodeA discovered itself!")
		}
	}

	now := time.Now().UTC()
	nodeA.UpdatePeerSyncStatus("node-b-002", now, "ok")
	st := nodeA.Status()
	if !st.Enabled || len(st.DiscoveredPeers) != 1 || st.DiscoveredPeers[0].LastSyncStatus != "ok" {
		t.Fatalf("unexpected nodeA Status(): %+v", st)
	}

	// One-shot DiscoverOnce targeting nodeB.
	foundOnce, err := DiscoverOnce(ctx, DiscoveryConfig{
		ListenAddr:       "127.0.0.1:0",
		PeerAddresses:    []string{nodeB.LocalUDPAddr()},
		DisableMulticast: true,
		DisableBroadcast: true,
		DisableMDNS:      true,
	}, 250*time.Millisecond)
	if err != nil {
		t.Fatalf("DiscoverOnce error = %v", err)
	}
	if len(foundOnce) != 1 || foundOnce[0].NodeID != "node-b-002" {
		t.Fatalf("expected DiscoverOnce to find node-b-002, got %+v", foundOnce)
	}

	// Stop nodeB and verify bye packet triggers immediate removal on nodeA.
	_ = nodeB.Stop()
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(nodeA.Peers()) == 0 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if len(nodeA.Peers()) != 0 {
		t.Fatalf("expected nodeA to remove nodeB after bye beacon, still has %+v", nodeA.Peers())
	}

	mu.Lock()
	discLen, expLen := len(discovered), len(expired)
	mu.Unlock()
	if discLen == 0 || expLen == 0 {
		t.Fatalf("expected discovery and expiry callbacks invoked, got disc=%d exp=%d", discLen, expLen)
	}
}

func TestDiscoveryBroadcastNowAndCountChangeListener(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Nil receiver must safely no-op.
	var nilSvc *DiscoveryService
	nilSvc.BroadcastNow(ctx)

	var (
		mu      sync.Mutex
		mcpCnt  int
		skillCt int
		events  []models.DiscoveredPeer
	)

	nodeB := NewDiscoveryService(DiscoveryConfig{
		NodeID:           "node-b-counts",
		NodeName:         "beta-counts",
		HTTPPort:         18432,
		ListenAddr:       "127.0.0.1:0",
		DisableMulticast: true,
		DisableBroadcast: true,
		DisableMDNS:      true,
		AnnounceInterval: 10 * time.Second,
		PeerTTL:          15 * time.Second,
		StatsFunc: func(context.Context) (int, int, int, int) {
			mu.Lock()
			defer mu.Unlock()
			return mcpCnt, skillCt, 0, 0
		},
	})
	if err := nodeB.Start(ctx); err != nil {
		t.Fatalf("nodeB.Start error = %v", err)
	}
	defer func() { _ = nodeB.Stop() }()

	nodeA := NewDiscoveryService(DiscoveryConfig{
		NodeID:           "node-a-counts",
		NodeName:         "alpha-counts",
		HTTPPort:         18431,
		ListenAddr:       "127.0.0.1:0",
		PeerAddresses:    []string{nodeB.LocalUDPAddr()},
		DisableMulticast: true,
		DisableBroadcast: true,
		DisableMDNS:      true,
		AnnounceInterval: 10 * time.Second,
		PeerTTL:          15 * time.Second,
		OnPeerDiscovered: func(p models.DiscoveredPeer) {
			mu.Lock()
			events = append(events, p)
			mu.Unlock()
		},
	})
	if err := nodeA.Start(ctx); err != nil {
		t.Fatalf("nodeA.Start error = %v", err)
	}
	defer func() { _ = nodeA.Stop() }()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(events)
		mu.Unlock()
		if n >= 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	mu.Lock()
	if len(events) == 0 {
		mu.Unlock()
		t.Fatal("expected initial peer discovery event")
	}
	mcpCnt = 2
	skillCt = 5
	before := len(events)
	mu.Unlock()

	nodeB.BroadcastNow(ctx)

	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(events)
		mu.Unlock()
		if n > before {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	mu.Lock()
	after := len(events)
	mu.Unlock()
	if after <= before {
		t.Fatalf("expected OnPeerDiscovered to re-fire after count change, before=%d after=%d", before, after)
	}
	peersA := nodeA.Peers()
	if len(peersA) != 1 || peersA[0].MCPCount != 2 || peersA[0].SkillCount != 5 {
		t.Fatalf("unexpected updated peer counts: %+v", peersA)
	}
}
