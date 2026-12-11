package network

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// DefaultHTTPPort is the default TCP port used by `mcp-pita serve` and `mcp-pita ui`.
const DefaultHTTPPort = "8420"

// NormalizeListenAddr normalizes user-supplied --addr values into a Go net.Listen
// network name ("tcp", "tcp4", or "tcp6") and host:port address.
//
// Supported forms include:
//   - "" or ":8420"          -> ("tcp",  ":8420")
//   - "8420"                 -> ("tcp",  ":8420")
//   - "192.168.1.50"         -> ("tcp4", "192.168.1.50:<defaultPort>")
//   - "192.168.1.50:9000"    -> ("tcp4", "192.168.1.50:9000")
//   - "0.0.0.0"              -> ("tcp4", "0.0.0.0:<defaultPort>")
//   - "0.0.0.0:8420"         -> ("tcp4", "0.0.0.0:8420")
//   - "::1" or "[::1]"       -> ("tcp6", "[::1]:<defaultPort>")
//   - "http://10.0.0.5:8420" -> ("tcp4", "10.0.0.5:8420")
func NormalizeListenAddr(rawAddr, defaultPort string) (networkName, normalizedAddr string, err error) {
	defPort := strings.TrimSpace(defaultPort)
	if defPort == "" {
		defPort = DefaultHTTPPort
	}
	if _, err := parsePortNumber(defPort); err != nil {
		return "", "", fmt.Errorf("invalid default port %q: %w", defaultPort, err)
	}

	trimmed := strings.TrimSpace(rawAddr)
	if strings.Contains(trimmed, "://") {
		u, parseErr := url.Parse(trimmed)
		if parseErr != nil || u.Host == "" {
			return "", "", fmt.Errorf("invalid listen address URL %q", rawAddr)
		}
		trimmed = u.Host
	} else {
		trimmed = strings.TrimSuffix(trimmed, "/")
	}

	if trimmed == "" {
		return "tcp", ":" + defPort, nil
	}

	if isNumericString(trimmed) {
		if _, err := parsePortNumber(trimmed); err != nil {
			return "", "", fmt.Errorf("invalid port in %q: %w", rawAddr, err)
		}
		return "tcp", ":" + trimmed, nil
	}

	var host, port string

	switch {
	case strings.HasPrefix(trimmed, ":"):
		if strings.HasPrefix(trimmed, ":::") {
			host = "::"
			port = strings.TrimPrefix(trimmed, ":::")
		} else if ip := net.ParseIP(trimmed); ip != nil {
			host = ip.String()
			port = defPort
		} else {
			host = ""
			port = strings.TrimPrefix(trimmed, ":")
		}
	default:
		unwrapped := trimmed
		if strings.HasPrefix(unwrapped, "[") && strings.HasSuffix(unwrapped, "]") {
			unwrapped = unwrapped[1 : len(unwrapped)-1]
		}
		if ip := net.ParseIP(unwrapped); ip != nil {
			host = ip.String()
			port = defPort
		} else {
			h, p, splitErr := net.SplitHostPort(trimmed)
			if splitErr == nil {
				host = h
				port = p
			} else if !strings.Contains(trimmed, ":") {
				host = trimmed
				port = defPort
			} else {
				return "", "", fmt.Errorf("invalid listen address %q: %w", rawAddr, splitErr)
			}
		}
	}

	if strings.TrimSpace(port) == "" {
		port = defPort
	}
	if _, err := parsePortNumber(port); err != nil {
		return "", "", fmt.Errorf("invalid port in %q: %w", rawAddr, err)
	}

	cleanHost := strings.Trim(strings.TrimSpace(host), "[]")
	if cleanHost == "" {
		return "tcp", ":" + port, nil
	}
	if ip := net.ParseIP(cleanHost); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			return "tcp4", net.JoinHostPort(ip4.String(), port), nil
		}
		return "tcp6", net.JoinHostPort(ip.String(), port), nil
	}
	return "tcp", net.JoinHostPort(cleanHost, port), nil
}

func parsePortNumber(raw string) (int, error) {
	if !isNumericString(raw) {
		return 0, fmt.Errorf("port must be numeric, got %q", raw)
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 || n > 65535 {
		return 0, fmt.Errorf("port %q out of range (0..65535)", raw)
	}
	return n, nil
}

// IsLoopbackListenAddr reports whether addr targets loopback only (127.0.0.0/8, ::1, or localhost).
func IsLoopbackListenAddr(addr string) bool {
	host, _, ok := splitBindHostPort(strings.TrimSpace(addr))
	if !ok {
		host = strings.TrimSpace(addr)
	}
	clean := strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]"))
	if clean == "localhost" {
		return true
	}
	if ip := net.ParseIP(clean); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

// ActiveIPv4Addresses returns sorted active non-loopback unicast IPv4 addresses on this host.
func ActiveIPv4Addresses() []string {
	return activeNonLoopbackIPv4s()
}

// ActiveIPv4Broadcasts computes directed IPv4 broadcast addresses for all active,
// non-loopback, broadcast-capable IPv4 network interfaces on this host.
func ActiveIPv4Broadcasts() []net.IP {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}

	seen := make(map[string]bool)
	var bcasts []net.IP
	for _, iface := range ifaces {
		if (iface.Flags&net.FlagUp) == 0 || (iface.Flags&net.FlagLoopback) != 0 {
			continue
		}
		if (iface.Flags & net.FlagBroadcast) == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok || ipNet == nil {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsUnspecified() || ip4.IsLinkLocalUnicast() {
				continue
			}
			mask := ipNet.Mask
			if len(mask) == net.IPv6len {
				mask = mask[12:]
			}
			if len(mask) != net.IPv4len {
				continue
			}
			bcast := make(net.IP, net.IPv4len)
			for i := 0; i < net.IPv4len; i++ {
				bcast[i] = ip4[i] | ^mask[i]
			}
			s := bcast.String()
			if !seen[s] && !bcast.Equal(ip4) {
				seen[s] = true
				bcasts = append(bcasts, bcast)
			}
		}
	}
	return bcasts
}

func firstInterfaceIPv4(iface *net.Interface) net.IP {
	if iface == nil {
		return nil
	}
	addrs, err := iface.Addrs()
	if err != nil {
		return nil
	}
	for _, addr := range addrs {
		var ip net.IP
		switch v := addr.(type) {
		case *net.IPNet:
			ip = v.IP
		case *net.IPAddr:
			ip = v.IP
		}
		if ip == nil {
			continue
		}
		if ip4 := ip.To4(); ip4 != nil {
			return ip4
		}
	}
	return nil
}

// ListenTCP normalizes rawAddr, binds with SO_REUSEADDR, and returns the bound
// net.Listener along with the normalized listen address and an actionable error if binding fails.
func ListenTCP(ctx context.Context, rawAddr, defaultPort string) (net.Listener, string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	networkName, normalizedAddr, err := NormalizeListenAddr(rawAddr, defaultPort)
	if err != nil {
		return nil, "", err
	}

	lc := net.ListenConfig{
		Control: reuseAddrControl,
	}
	ln, err := lc.Listen(ctx, networkName, normalizedAddr)
	if err != nil {
		lowerErr := strings.ToLower(err.Error())
		if strings.Contains(lowerErr, "assign requested address") || strings.Contains(lowerErr, "cannot assign") {
			localIPs := ActiveIPv4Addresses()
			if len(localIPs) > 0 {
				return nil, normalizedAddr, fmt.Errorf("listen %s %s: %w (detected host IPv4s: %s; try --addr :%s or --addr %s:%s)",
					networkName, normalizedAddr, err, strings.Join(localIPs, ", "), DefaultHTTPPort, localIPs[0], DefaultHTTPPort)
			}
		}
		return nil, normalizedAddr, fmt.Errorf("listen %s %s: %w", networkName, normalizedAddr, err)
	}
	return ln, ln.Addr().String(), nil
}

// CheckURLReachable verifies directly (bypassing any system HTTP proxy) that the server
// responds with HTTP 200 on <baseURL>/api/v1/health within timeout.
// If unreachable or reset, it returns an actionable OS firewall hint.
func CheckURLReachable(ctx context.Context, baseURL string, timeout time.Duration) (bool, string) {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		return false, "empty share URL"
	}
	if timeout <= 0 {
		timeout = 1500 * time.Millisecond
	}
	if ctx == nil {
		ctx = context.Background()
	}
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, trimmed+"/api/v1/health", nil)
	if err != nil {
		return false, err.Error()
	}
	tr := &http.Transport{
		Proxy: nil,
	}
	defer tr.CloseIdleConnections()

	client := &http.Client{
		Timeout:   timeout,
		Transport: tr,
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, FirewallHint(trimmed, err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false, fmt.Sprintf("%s returned HTTP %d", trimmed, resp.StatusCode)
	}
	return true, ""
}

// FirewallHint builds a platform-specific remediation hint when a bound LAN address cannot be reached.
func FirewallHint(baseURL string, err error) string {
	exe, exeErr := os.Executable()
	if exeErr != nil || strings.TrimSpace(exe) == "" {
		exe = filepath.Clean(os.Args[0])
	}
	switch runtime.GOOS {
	case "darwin":
		return fmt.Sprintf("bound LAN endpoint %s is not reachable locally (%v) — macOS Application Firewall may be blocking unsigned/new incoming connections; allow it with: sudo /usr/libexec/ApplicationFirewall/socketfilterfw --add %q --unblockapp %q (or System Settings -> Network -> Firewall)",
			baseURL, err, exe, exe)
	case "linux":
		return fmt.Sprintf("bound LAN endpoint %s is not reachable locally (%v) — check host firewall rules (e.g. ufw / firewall-cmd) and route configuration", baseURL, err)
	default:
		return fmt.Sprintf("bound LAN endpoint %s is not reachable locally (%v) — verify local firewall rules allow inbound TCP traffic", baseURL, err)
	}
}
