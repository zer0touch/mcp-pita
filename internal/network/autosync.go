package network

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zer0touch/mcp-pita/internal/embeddings"
	"github.com/zer0touch/mcp-pita/internal/models"
	"github.com/zer0touch/mcp-pita/internal/store"
)

// DefaultAutoSyncInterval is the default cadence for periodic LAN/peer catalogue convergence.
const DefaultAutoSyncInterval = 60 * time.Second

// AutoSyncConfig configures automatic multi-host synchronization across saved and LAN-discovered peers.
type AutoSyncConfig struct {
	Store          *store.Store
	Embedder       embeddings.Embedder
	Discovery      *DiscoveryService
	Interval       time.Duration
	MeshToken      string
	SyncDiscovered bool
	SyncSavedAuto  bool
	SelfURLs       []string
	Logger         func(format string, args ...any)
}

// AutoSyncManager coordinates background and on-demand conflict-safe pulls across LAN/auto-sync peers.
type AutoSyncManager struct {
	cfg     AutoSyncConfig
	selfSet map[string]bool

	syncMu       sync.Mutex
	stateMu      sync.RWMutex
	lastMeshSync *time.Time
	running      atomic.Bool

	wakeCh chan struct{}

	runMu        sync.Mutex
	cancel       context.CancelFunc
	wg           sync.WaitGroup
	listenerOnce sync.Once
}

// NewAutoSyncManager constructs an AutoSyncManager from cfg.
func NewAutoSyncManager(cfg AutoSyncConfig) *AutoSyncManager {
	if cfg.Embedder == nil {
		cfg.Embedder = embeddings.NewLocalEmbedder(embeddings.DefaultDimensions)
	}
	if cfg.Interval <= 0 {
		cfg.Interval = DefaultAutoSyncInterval
	}
	selfSet := make(map[string]bool, len(cfg.SelfURLs))
	for _, u := range cfg.SelfURLs {
		if norm := normalizePeerURLKey(u); norm != "" {
			selfSet[norm] = true
		}
	}
	return &AutoSyncManager{
		cfg:     cfg,
		selfSet: selfSet,
		wakeCh:  make(chan struct{}, 1),
	}
}

// Start begins the background auto-sync loop and subscribes to LAN peer discovery notifications.
func (m *AutoSyncManager) Start(parent context.Context) error {
	if parent == nil {
		parent = context.Background()
	}

	m.runMu.Lock()
	defer m.runMu.Unlock()
	if m.running.Load() {
		return nil
	}

	if m.cfg.Discovery != nil && m.cfg.SyncDiscovered {
		m.listenerOnce.Do(func() {
			m.cfg.Discovery.RegisterPeerListener(func(_ models.DiscoveredPeer) {
				m.TriggerWake()
			})
		})
	}

	runCtx, cancel := context.WithCancel(parent)
	m.cancel = cancel
	m.running.Store(true)

	m.wg.Add(1)
	go m.loop(runCtx)
	return nil
}

// Stop stops the background auto-sync loop and waits for it to finish cleanly.
func (m *AutoSyncManager) Stop() {
	m.runMu.Lock()
	if !m.running.Load() {
		m.runMu.Unlock()
		return
	}
	cancel := m.cancel
	m.cancel = nil
	m.running.Store(false)
	m.runMu.Unlock()

	if cancel != nil {
		cancel()
	}
	m.wg.Wait()
}

// TriggerWake requests an immediate asynchronous auto-sync cycle (non-blocking, coalesced).
func (m *AutoSyncManager) TriggerWake() {
	select {
	case m.wakeCh <- struct{}{}:
	default:
	}
}

func (m *AutoSyncManager) loop(ctx context.Context) {
	defer m.wg.Done()

	ticker := time.NewTicker(m.cfg.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-m.wakeCh:
			// Brief debounce so simultaneous beacons coalesce into one pass.
			timer := time.NewTimer(75 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			m.runAndLog(ctx)
		case <-ticker.C:
			m.runAndLog(ctx)
		}
	}
}

func (m *AutoSyncManager) runAndLog(ctx context.Context) {
	if ctx.Err() != nil || m.cfg.Store == nil {
		return
	}
	syncCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	res := m.SyncNow(syncCtx)
	if m.cfg.Logger != nil && (res.SyncedPeers > 0 || res.FailedPeers > 0) {
		added, updated := countSyncDelta(res)
		if added > 0 || updated > 0 || res.FailedPeers > 0 {
			m.cfg.Logger("mesh auto-sync: peers=%d failed=%d added=%d updated=%d",
				res.SyncedPeers, res.FailedPeers, added, updated)
		}
	}
}

// SyncNow performs an immediate conflict-safe zero-trust synchronization pass across all
// saved auto-sync peers and live LAN-discovered peers.
func (m *AutoSyncManager) SyncNow(ctx context.Context) models.MeshSyncResult {
	if ctx == nil {
		ctx = context.Background()
	}
	out := models.MeshSyncResult{
		SyncedAt: time.Now().UTC(),
		Results:  []models.SyncResult{},
	}
	if m.cfg.Store == nil {
		return out
	}

	m.syncMu.Lock()
	defer m.syncMu.Unlock()

	savedPeers, listErr := m.cfg.Store.ListPeers(ctx)
	if listErr != nil {
		out.FailedPeers++
		out.Results = append(out.Results, models.SyncResult{
			SyncedAt: out.SyncedAt,
			Errors:   []string{listErr.Error()},
		})
		return out
	}

	savedByURL := make(map[string]models.SyncPeer, len(savedPeers))
	for _, p := range savedPeers {
		if norm := normalizePeerURLKey(p.URL); norm != "" {
			savedByURL[norm] = p
		}
	}

	pullOpts := PullOptions{
		Embedder:              m.cfg.Embedder,
		PreserveNewer:         true,
		QuietAuditIfUnchanged: true,
	}

	syncedURLs := make(map[string]bool)

	if m.cfg.SyncSavedAuto {
		for _, p := range savedPeers {
			if !p.AutoSync {
				continue
			}
			normURL := normalizePeerURLKey(p.URL)
			if normURL == "" || m.selfSet[normURL] || syncedURLs[normURL] {
				continue
			}
			syncedURLs[normURL] = true

			res, pullErr := PullFromPeerWithOptions(ctx, m.cfg.Store, p.URL, p.APIToken, pullOpts)
			status := syncStatusSummary(res, pullErr)
			syncTS := nonZeroTime(res.SyncedAt, time.Now().UTC())
			_ = m.cfg.Store.UpdatePeerSyncStatus(ctx, p.ID, syncTS, status)
			if m.cfg.Discovery != nil {
				for _, dp := range m.cfg.Discovery.Peers() {
					if discoveredPeerMatchesURL(dp, normURL) {
						m.cfg.Discovery.UpdatePeerSyncStatus(dp.NodeID, syncTS, status)
					}
				}
			}

			if pullErr != nil {
				out.FailedPeers++
				if res.PeerURL == "" {
					res.PeerURL = p.URL
				}
				res.Errors = append(res.Errors, pullErr.Error())
			} else {
				out.SyncedPeers++
			}
			out.Results = append(out.Results, res)
		}
	}

	if m.cfg.SyncDiscovered && m.cfg.Discovery != nil {
		for _, dp := range m.cfg.Discovery.Peers() {
			targetURL := m.pickTargetURL(dp)
			normURL := normalizePeerURLKey(targetURL)
			if normURL == "" || m.selfSet[normURL] || syncedURLs[normURL] {
				continue
			}
			syncedURLs[normURL] = true

			token := strings.TrimSpace(m.cfg.MeshToken)
			saved, hasSaved := savedByURL[normURL]
			if hasSaved && strings.TrimSpace(saved.APIToken) != "" {
				token = strings.TrimSpace(saved.APIToken)
			}

			res, pullErr := PullFromPeerWithOptions(ctx, m.cfg.Store, targetURL, token, pullOpts)
			status := syncStatusSummary(res, pullErr)
			syncTS := nonZeroTime(res.SyncedAt, time.Now().UTC())

			m.cfg.Discovery.UpdatePeerSyncStatus(dp.NodeID, syncTS, status)
			if hasSaved {
				_ = m.cfg.Store.UpdatePeerSyncStatus(ctx, saved.ID, syncTS, status)
			}

			if pullErr != nil {
				out.FailedPeers++
				if res.PeerURL == "" {
					res.PeerURL = targetURL
				}
				res.Errors = append(res.Errors, pullErr.Error())
			} else {
				out.SyncedPeers++
			}
			out.Results = append(out.Results, res)
		}
	}

	now := time.Now().UTC()
	out.SyncedAt = now
	m.stateMu.Lock()
	m.lastMeshSync = &now
	m.stateMu.Unlock()

	return out
}

// Status builds a consolidated MeshStatus combining discovery state, auto-sync schedule,
// and whether each discovered peer is already pinned in the saved peers table.
func (m *AutoSyncManager) Status(ctx context.Context) models.MeshStatus {
	var st models.MeshStatus
	if m.cfg.Discovery != nil {
		st = m.cfg.Discovery.Status()
	} else {
		st.DiscoveredPeers = []models.DiscoveredPeer{}
	}

	st.AutoSync = m.running.Load() || m.cfg.SyncDiscovered || m.cfg.SyncSavedAuto
	if m.cfg.Interval > 0 {
		st.SyncIntervalSec = int(m.cfg.Interval.Seconds())
	}

	m.stateMu.RLock()
	if m.lastMeshSync != nil {
		ts := *m.lastMeshSync
		st.LastMeshSyncAt = &ts
	}
	m.stateMu.RUnlock()

	AnnotateSavedPeers(ctx, m.cfg.Store, &st)
	return st
}

func discoveredPeerMatchesURL(dp models.DiscoveredPeer, normURL string) bool {
	if normURL == "" {
		return false
	}
	if normalizePeerURLKey(dp.URL) == normURL {
		return true
	}
	for _, candidate := range dp.URLs {
		if normalizePeerURLKey(candidate) == normURL {
			return true
		}
	}
	return false
}

// AnnotateSavedPeers cross-references st.DiscoveredPeers against saved peers in store.
func AnnotateSavedPeers(ctx context.Context, st *store.Store, status *models.MeshStatus) {
	if status == nil {
		return
	}
	if status.DiscoveredPeers == nil {
		status.DiscoveredPeers = []models.DiscoveredPeer{}
	}
	if st == nil || len(status.DiscoveredPeers) == 0 {
		return
	}
	savedPeers, err := st.ListPeers(ctx)
	if err != nil || len(savedPeers) == 0 {
		return
	}

	savedByURL := make(map[string]models.SyncPeer, len(savedPeers))
	for _, p := range savedPeers {
		if key := normalizePeerURLKey(p.URL); key != "" {
			savedByURL[key] = p
		}
	}

	for i := range status.DiscoveredPeers {
		dp := &status.DiscoveredPeers[i]
		for _, candidate := range append([]string{dp.URL}, dp.URLs...) {
			if saved, ok := savedByURL[normalizePeerURLKey(candidate)]; ok {
				dp.SavedPeer = true
				if dp.LastSyncAt == nil && saved.LastSyncAt != nil {
					ts := *saved.LastSyncAt
					dp.LastSyncAt = &ts
				}
				if dp.LastSyncStatus == "" && saved.LastStatus != "" {
					dp.LastSyncStatus = saved.LastStatus
				}
				break
			}
		}
	}
}

func (m *AutoSyncManager) pickTargetURL(dp models.DiscoveredPeer) string {
	candidates := append([]string{dp.URL}, dp.URLs...)
	for _, u := range candidates {
		norm := normalizePeerURLKey(u)
		if norm != "" && !m.selfSet[norm] {
			return strings.TrimRight(strings.TrimSpace(u), "/")
		}
	}
	return ""
}

func normalizePeerURLKey(raw string) string {
	return strings.ToLower(strings.TrimRight(strings.TrimSpace(raw), "/"))
}

func syncStatusSummary(res models.SyncResult, pullErr error) string {
	if pullErr != nil {
		return truncateStatus("error: "+pullErr.Error(), 512)
	}
	if len(res.Errors) > 0 {
		return truncateStatus("partial: "+strings.Join(res.Errors, "; "), 512)
	}
	return "ok"
}

func nonZeroTime(t, fallback time.Time) time.Time {
	if t.IsZero() {
		return fallback
	}
	return t
}

func countSyncDelta(res models.MeshSyncResult) (added, updated int) {
	for _, r := range res.Results {
		added += r.MCPsAdded + r.SkillsAdded + r.PluginsAdded + r.RolesAdded + r.MemoriesAdded
		updated += r.MCPsUpdated + r.SkillsUpdated + r.PluginsUpdated + r.RolesUpdated + r.MemoriesUpdated
	}
	return added, updated
}
