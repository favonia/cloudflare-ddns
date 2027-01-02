package protocol

import (
	"context"
	"net"
	"net/http"
	"syscall"
	"testing"

	"github.com/hashicorp/go-retryablehttp"
	"github.com/stretchr/testify/require"

	"github.com/favonia/cloudflare-ddns/internal/ipnet"
	"github.com/favonia/cloudflare-ddns/internal/pp"
)

func failedDial(ip string, cause error) error {
	return &net.OpError{ //nolint:exhaustruct_v5 // Only the remote address and error matter.
		Op: "dial", Net: "tcp", Addr: &net.TCPAddr{IP: net.ParseIP(ip), Port: 443, Zone: ""}, Err: cause,
	}
}

func TestFamilyEvidenceAfterHTTPRetries(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"unsupported", failedDial("2001:db8::1", syscall.EAFNOSUPPORT), true},
		{"unreachable", failedDial("2001:db8::1", syscall.ENETUNREACH), true},
		{"other-family", failedDial("192.0.2.1", syscall.ENETUNREACH), false},
		{"refused", failedDial("2001:db8::1", syscall.ECONNREFUSED), false},
		{"timeout", context.DeadlineExceeded, false},
		{"no-target", syscall.ENETUNREACH, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			client := retryablehttp.NewClient()
			client.Logger = nil
			client.RetryMax = 1
			client.RetryWaitMin, client.RetryWaitMax = 0, 0
			client.HTTPClient.Transport = roundTripperFunc(func(*http.Request) (*http.Response, error) {
				return nil, tc.err
			})
			h := httpCore{ipFamily: ipnet.IP6, url: "https://example.org", method: http.MethodGet} //nolint:exhaustruct_v5
			_, ok, unsupported := h.getBodyWithRetryableClient(t.Context(), pp.NewSilent(), client)
			require.False(t, ok)
			require.Equal(t, tc.want, unsupported)
		})
	}
}

func TestTraceFamilyEvidenceRequiresConsistentFailures(t *testing.T) {
	t.Parallel()

	p := CloudflareTrace{
		ProviderName: "trace",
		URLs:         map[ipnet.Family][]string{ipnet.IP4: {"https://one.example/", "https://two.example/"}},
	}
	for _, mixed := range []bool{false, true} {
		client := &http.Client{ //nolint:exhaustruct_v5 // No network access.
			Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
				if mixed && req.URL.Host == "two.example" {
					return nil, failedDial("192.0.2.2", syscall.ECONNREFUSED)
				}
				return nil, failedDial("192.0.2.1", syscall.ENETUNREACH)
			}),
		}
		result, unsupported := p.getRawDataWithHTTPClient(t.Context(), pp.NewSilent(), ipnet.IP4, 32, client)
		require.False(t, result.Available)
		require.Equal(t, !mixed, unsupported)
	}
}

func TestLocalAutoFamilyEvidence(t *testing.T) {
	t.Parallel()

	p := LocalAuto{ProviderName: "auto", RemoteUDPAddr: "[2001:db8::1]:53"}
	result, unsupported := p.getRawDataWithDialContext(t.Context(), pp.NewSilent(), ipnet.IP6, 64,
		func(context.Context, string, string) (net.Conn, error) {
			return nil, &net.OpError{ //nolint:exhaustruct_v5 // Simulate a failed UDP dial.
				Op: "dial", Net: "udp6", Err: syscall.ENETUNREACH,
				Addr: &net.UDPAddr{IP: net.ParseIP("2001:db8::1"), Port: 53, Zone: ""},
			}
		})
	require.False(t, result.Available)
	require.True(t, unsupported)
}
