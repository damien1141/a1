package fetchtool

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIsBlockedIP pins the SSRF range policy: cloud-metadata and
// link-local blocked, loopback and RFC1918 allowed (self-hosted SearXNG
// lives on both), and the v4-mapped v6 form of a metadata address cannot
// slip past a v4-only check.
func TestIsBlockedIP(t *testing.T) {
	blocked := []string{
		"169.254.169.254", // AWS/GCP/Azure metadata
		"169.254.1.1",     // rest of link-local v4
		"fe80::1",         // link-local v6
		"fd00:ec2::254",   // AWS IPv6 metadata
	}
	allowed := []string{
		"127.0.0.1", "10.0.0.1", "172.16.5.5", "192.168.1.100", // SearXNG setups
		"::1", "8.8.8.8",
	}
	for _, s := range blocked {
		assert.True(t, isBlockedIP(net.ParseIP(s)), "%s must be blocked", s)
	}
	for _, s := range allowed {
		assert.False(t, isBlockedIP(net.ParseIP(s)), "%s must be allowed", s)
	}
	// v4-in-v6 form of the metadata address.
	assert.True(t, isBlockedIP(net.ParseIP("::ffff:169.254.169.254")),
		"v4-mapped metadata must be blocked")
}

// TestGuardedDialContext_BlocksMetadataDialsWithoutA Server: a literal
// metadata IP resolves without DNS and is refused before any dial.
func TestGuardedDialContext_BlocksMetadata(t *testing.T) {
	_, err := guardedDialContext(t.Context(), "tcp", "169.254.169.254:80")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "fetch blocked")
	assert.Contains(t, err.Error(), "169.254.169.254")
}

// TestGuardedDialContext_AllowsLoopback: the dialer reaches an httptest
// server — the guard is not a blanket private-space ban.
func TestGuardedDialContext_AllowsLoopback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	conn, err := guardedDialContext(t.Context(), "tcp", srv.Listener.Addr().String())
	require.NoError(t, err)
	require.NotNil(t, conn)
	assert.NoError(t, conn.Close())
}

// TestFetchOne_MetadataBlockedEndToEnd: the guard rides fetchOne's client,
// so a model-named metadata URL fails with a clear error instead of
// returning the instance role's credentials.
func TestFetchOne_MetadataBlockedEndToEnd(t *testing.T) {
	res := fetchOne(t.Context(), "http://169.254.169.254/latest/meta-data/iam/security-credentials/", fetchOptions{method: http.MethodGet})
	require.Error(t, res.err)
	assert.Contains(t, res.err.Error(), "fetch blocked")

	// A redirect hop to metadata is caught too: the guard is on the dial,
	// not on the requested URL.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
	}))
	defer srv.Close()
	res = fetchOne(t.Context(), srv.URL, fetchOptions{method: http.MethodGet})
	require.Error(t, res.err, "redirect to metadata must fail")
	assert.Contains(t, res.err.Error(), "fetch blocked")
}

// TestFetchOne_LoopbackStillWorks: the guard does not break the documented
// self-hosted setup (SearXNG on 127.0.0.1) or plain httptest fetches.
func TestFetchOne_LoopbackStillWorks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("local searxng"))
	}))
	defer srv.Close()

	res := fetchOne(t.Context(), srv.URL, fetchOptions{method: http.MethodGet})
	require.NoError(t, res.err)
	assert.Equal(t, "local searxng", res.bodyText)
}
