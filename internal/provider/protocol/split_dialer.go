package protocol

import (
	"context"
	"errors"
	"net"
	"net/http"
	"syscall"
	"time"

	"github.com/hashicorp/go-retryablehttp"

	"github.com/favonia/cloudflare-ddns/internal/ipnet"
)

// This file contains mechanisms to limit connections to only IPv4 or IPv6.

var errBlockedNetwork = errors.New("blocked network")

func filterIP6Only(_ context.Context, network, _ string, _ syscall.RawConn) error {
	switch network {
	case "tcp6", "udp6", "ip6":
		return nil // allowed
	default:
		return errBlockedNetwork
	}
}

func filterIP4Only(_ context.Context, network, _ string, _ syscall.RawConn) error {
	switch network {
	case "tcp4", "udp4", "ip4":
		return nil // allowed
	default:
		return errBlockedNetwork
	}
}

func newControlledDialer(control func(context.Context, string, string, syscall.RawConn) error) *net.Dialer {
	return &net.Dialer{ //nolint:exhaustruct_v5
		Timeout:        30 * time.Second,
		KeepAlive:      30 * time.Second,
		ControlContext: control,
	}
}

func newControlledTransport(control func(context.Context, string, string, syscall.RawConn) error) http.RoundTripper {
	protocols := &http.Protocols{}
	protocols.SetHTTP1(true)
	protocols.SetHTTP2(true)

	return &http.Transport{ //nolint:exhaustruct_v5
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           newControlledDialer(control).DialContext,
		Protocols:             protocols,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
}

func newControlledClient(control func(context.Context, string, string, syscall.RawConn) error) *http.Client {
	return &http.Client{Transport: newControlledTransport(control)} //nolint:exhaustruct_v5
}

//nolint:gochecknoglobals
var sharedSplitClient = map[ipnet.Family]*http.Client{
	ipnet.IP4: newControlledClient(filterIP4Only),
	ipnet.IP6: newControlledClient(filterIP6Only),
}

// SharedSplitClient returns the shared [http.Client] that allows only the traffic of specified IP family.
func SharedSplitClient(ipFamily ipnet.Family) *http.Client {
	return sharedSplitClient[ipFamily]
}

// SharedRetryableSplitClient returns a [retryablehttp.Client] with the shared underlying [http.Client]
// that allows only the traffic of specified IP family.
func SharedRetryableSplitClient(ipFamily ipnet.Family) *retryablehttp.Client {
	c := retryablehttp.NewClient()
	c.HTTPClient = SharedSplitClient(ipFamily)
	c.Logger = nil
	return c
}

// CloseIdleConnections closes all idle connections after making detecting the IP addresses.
func CloseIdleConnections() {
	for _, client := range ipnet.Bindings(sharedSplitClient) {
		client.CloseIdleConnections()
	}
}

// Only a failed dial to an address of the requested family is evidence.
// In particular, a lookup failure or a reply from a resolver is insufficient.
func likelyUnsupportedFamily(err error, family ipnet.Family) bool {
	var op *net.OpError
	if !errors.As(err, &op) || op.Op != "dial" ||
		(!errors.Is(op.Err, syscall.EAFNOSUPPORT) && !errors.Is(op.Err, syscall.ENETUNREACH)) {
		return false
	}
	switch addr := op.Addr.(type) {
	case *net.TCPAddr:
		return family.Matches(addr.AddrPort().Addr())
	case *net.UDPAddr:
		return family.Matches(addr.AddrPort().Addr())
	default:
		return false
	}
}
