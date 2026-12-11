package network

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNormalizeListenAddr(t *testing.T) {
	tests := []struct {
		name     string
		raw      string
		defPort  string
		wantNet  string
		wantAddr string
		wantErr  bool
	}{
		{name: "empty uses default port", raw: "", defPort: "8420", wantNet: "tcp", wantAddr: ":8420"},
		{name: "colon port", raw: ":9090", defPort: "8420", wantNet: "tcp", wantAddr: ":9090"},
		{name: "bare port", raw: "8787", defPort: "8420", wantNet: "tcp", wantAddr: ":8787"},
		{name: "bare ipv4 adds default port", raw: "192.168.1.50", defPort: "8420", wantNet: "tcp4", wantAddr: "192.168.1.50:8420"},
		{name: "ipv4 with port", raw: "192.168.1.50:9001", defPort: "8420", wantNet: "tcp4", wantAddr: "192.168.1.50:9001"},
		{name: "wildcard ipv4 bare", raw: "0.0.0.0", defPort: "8420", wantNet: "tcp4", wantAddr: "0.0.0.0:8420"},
		{name: "wildcard ipv4 with port", raw: "0.0.0.0:8420", defPort: "8420", wantNet: "tcp4", wantAddr: "0.0.0.0:8420"},
		{name: "http url with port", raw: "http://192.168.1.50:8420/", defPort: "8420", wantNet: "tcp4", wantAddr: "192.168.1.50:8420"},
		{name: "http url without port", raw: "http://10.0.0.9", defPort: "8420", wantNet: "tcp4", wantAddr: "10.0.0.9:8420"},
		{name: "bare ipv6 loopback", raw: "::1", defPort: "8420", wantNet: "tcp6", wantAddr: "[::1]:8420"},
		{name: "bracketed ipv6 bare", raw: "[::1]", defPort: "8420", wantNet: "tcp6", wantAddr: "[::1]:8420"},
		{name: "bracketed ipv6 with port", raw: "[::1]:9443", defPort: "8420", wantNet: "tcp6", wantAddr: "[::1]:9443"},
		{name: "bare hostname", raw: "localhost", defPort: "8420", wantNet: "tcp", wantAddr: "localhost:8420"},
		{name: "hostname with empty port", raw: "localhost:", defPort: "8420", wantNet: "tcp", wantAddr: "localhost:8420"},
		{name: "out of range port", raw: "127.0.0.1:70000", defPort: "8420", wantErr: true},
		{name: "non numeric port", raw: "127.0.0.1:abc", defPort: "8420", wantErr: true},
		{name: "bad url", raw: "http://", defPort: "8420", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotNet, gotAddr, err := NormalizeListenAddr(tc.raw, tc.defPort)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got net=%q addr=%q", tc.raw, gotNet, gotAddr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.raw, err)
			}
			if gotNet != tc.wantNet || gotAddr != tc.wantAddr {
				t.Fatalf("NormalizeListenAddr(%q) = (%q, %q), want (%q, %q)", tc.raw, gotNet, gotAddr, tc.wantNet, tc.wantAddr)
			}
		})
	}
}

func TestIsLoopbackListenAddr(t *testing.T) {
	if !IsLoopbackListenAddr("127.0.0.1:8420") {
		t.Fatal("expected 127.0.0.1:8420 to be loopback")
	}
	if !IsLoopbackListenAddr("[::1]:8420") {
		t.Fatal("expected [::1]:8420 to be loopback")
	}
	if !IsLoopbackListenAddr("localhost:8420") {
		t.Fatal("expected localhost:8420 to be loopback")
	}
	if IsLoopbackListenAddr("0.0.0.0:8420") {
		t.Fatal("0.0.0.0:8420 must not be classified as loopback")
	}
	if IsLoopbackListenAddr(":8420") {
		t.Fatal(":8420 must not be classified as loopback")
	}
	if IsLoopbackListenAddr("192.168.1.50:8420") {
		t.Fatal("192.168.1.50:8420 must not be classified as loopback")
	}
}

func TestListenTCPAndCheckURLReachable(t *testing.T) {
	ctx := context.Background()
	ln, bound, err := ListenTCP(ctx, "127.0.0.1:0", DefaultHTTPPort)
	if err != nil {
		t.Fatalf("ListenTCP(127.0.0.1:0) failed: %v", err)
	}
	ln.Close()
	if !strings.HasPrefix(bound, "127.0.0.1:") {
		t.Fatalf("expected bound address starting with 127.0.0.1:, got %q", bound)
	}

	// Wildcard IPv4 binds strictly on IPv4 (tcp4).
	ln4, bound4, err := ListenTCP(ctx, "0.0.0.0:0", DefaultHTTPPort)
	if err != nil {
		t.Fatalf("ListenTCP(0.0.0.0:0) failed: %v", err)
	}
	ln4.Close()
	if !strings.HasPrefix(bound4, "0.0.0.0:") {
		t.Fatalf("expected bound IPv4 wildcard 0.0.0.0:, got %q", bound4)
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/health" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}))
	ok, msg := CheckURLReachable(ctx, ts.URL, time.Second)
	if !ok || msg != "" {
		t.Fatalf("expected reachable server, got ok=%t msg=%q", ok, msg)
	}
	ts.Close()

	ok, msg = CheckURLReachable(ctx, ts.URL, 500*time.Millisecond)
	if ok || msg == "" {
		t.Fatalf("expected unreachable warning after server close, got ok=%t msg=%q", ok, msg)
	}
}
