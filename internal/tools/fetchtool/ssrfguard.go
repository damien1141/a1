package fetchtool

import (
	"context"
	"fmt"
	"net"
	"net/http"
)

// SSRF guard for the generic fetch path.
//
// fetchOne dials ANY host the model names, redirects included. A
// prompt-injected "fetch http://169.254.169.254/latest/meta-data/iam/
// security-credentials/" would otherwise hand the model the cloud's
// instance credentials — the fetch never leaves the box, but the response
// is plain text the model can quote. Turnstone's web.py guards the same
// hole with ip_classify lanes and a DNS-pinned transport; this is the
// Go-shaped equivalent.
//
// Policy:
//   - BLOCK link-local and cloud-metadata addresses: 169.254.0.0/16
//     (AWS/GCP/Azure metadata at 169.254.169.254), fd00:ec2::254 (AWS
//     IPv6 metadata), fe80::/10.
//   - ALLOW loopback and RFC1918: a self-hosted SearXNG at
//     127.0.0.1:8888 or a LAN box is a documented a1 setup (see
//     searchconfig.go), and refusing private space would break it. The
//     threat is the cloud's metadata service, not the LAN.
//   - The validated IP is the one dialed: check and connect cannot drift,
//     so a DNS answer that changes between validation and use cannot
//     smuggle a metadata address past the gate (no rebinding window).
//
// Only fetchOne is guarded. The search engines build their own clients
// against fixed semi-trusted API hosts (npm, GitHub, arXiv, …) and the
// operator-configured SearXNG URL; the guard covers the arbitrary-URL
// path, which is the only one the model can point anywhere.

var (
	metadataV4  = net.IPNet{IP: net.IPv4(169, 254, 0, 0), Mask: net.CIDRMask(16, 32)}
	linkLocalV6 = net.IPNet{IP: net.ParseIP("fe80::"), Mask: net.CIDRMask(10, 128)}
	// AWS IPv6 metadata endpoint (fd00:ec2::254/128).
	awsV6Meta = net.IPNet{IP: net.ParseIP("fd00:ec2::254"), Mask: net.CIDRMask(128, 128)}
)

// isBlockedIP reports whether ip is a link-local / cloud-metadata address.
// IPv4-in-IPv6 forms are unwrapped first so ::ffff:169.254.169.254 cannot
// slip past a v4-only check.
func isBlockedIP(ip net.IP) bool {
	if v4 := ip.To4(); v4 != nil {
		return metadataV4.Contains(v4)
	}
	if linkLocalV6.Contains(ip) || awsV6Meta.Contains(ip) {
		return true
	}
	// A v4-mapped v6 address that To4() somehow rejected (malformed) is
	// not blockable by range — treat unknown shapes as allowed; the
	// literal metadata hostnames still resolve into the blocked ranges.
	return false
}

// blockedHostError names the host and the resolved address so the error
// tells the model (and the user) exactly what was refused and why.
func blockedHostError(host string, ip net.IP) error {
	return fmt.Errorf("fetch blocked: %s resolves to %s (cloud metadata / link-local address)", host, ip)
}

// guardedTr is the shared guarded transport for fetchOne: cloned from
// http.DefaultTransport at init (TLS, HTTP/2, pooling intact), dial step
// swapped. One clone serves every fetch, so connections keep pooling.
var guardedTr = guardedTransport()

// guardedDialContext resolves addr, refuses metadata/link-local answers,
// and dials the FIRST validated address — falling over to the next only
// on dial failure. Every IP dialed was checked, and every checked IP is
// dialable: the transport cannot reach an address the guard did not see.
func guardedDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("fetch blocked: malformed address %q", addr)
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("fetch blocked: %s resolves to nothing", host)
	}

	var validated []net.IP
	for _, ipa := range ips {
		if isBlockedIP(ipa.IP) {
			// One blocked answer is enough: the host IS the metadata
			// service (or is load-balanced onto it). Refuse loudly
			// rather than hoping another A record is clean.
			return nil, blockedHostError(host, ipa.IP)
		}
		validated = append(validated, ipa.IP)
	}

	dialer := &net.Dialer{Timeout: fetchDefaultTimeout}
	var lastErr error
	for _, ip := range validated {
		target := net.JoinHostPort(ip.String(), port)
		conn, err := dialer.DialContext(ctx, network, target)
		if err == nil {
			return conn, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

// guardedTransport clones http.DefaultTransport (TLS, HTTP/2, pooling
// intact) and swaps only the dial step. A nil-safe helper so fetchOne's
// client construction stays one line.
func guardedTransport() *http.Transport {
	tr, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		// DefaultTransport changed shape — fall back to a bare transport
		// rather than panic; still guarded, just without pooling.
		tr = &http.Transport{}
	} else {
		tr = tr.Clone()
	}
	tr.DialContext = guardedDialContext
	return tr
}
