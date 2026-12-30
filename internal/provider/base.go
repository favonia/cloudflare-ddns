// Package provider constructs and configures public IP address detectors and
// defines the Provider interface they implement.
//
// Constructors use the environment variable name (envKey) to identify the
// source of configuration errors. Protocol implementations live in provider/protocol.
package provider

import (
	"context"

	"github.com/favonia/cloudflare-ddns/internal/ipnet"
	"github.com/favonia/cloudflare-ddns/internal/pp"
	"github.com/favonia/cloudflare-ddns/internal/provider/protocol"
)

//go:generate go tool mockgen -typed -destination=../mocks/mock_provider.go -package=mocks . Provider

// DetectionResult holds the raw data for one IP family and reports whether
// that data is available for this run. Resource-specific targets are derived
// from the raw entries.
//
// The results map contains one entry for each family managed in this run.
// An absent family is out of scope. Available is false when detection data is
// temporarily unavailable. When Available is true, the data is known, and an
// empty list of entries represents an explicitly empty result.
type DetectionResult = protocol.DetectionResult

// NewKnownDetectionResult builds the managed deterministic raw-data state.
func NewKnownDetectionResult(rawEntries []ipnet.RawEntry) DetectionResult {
	return protocol.NewKnownDetectionResult(rawEntries)
}

// NewUnavailableDetectionResult builds the managed temporary-unavailability state.
func NewUnavailableDetectionResult() DetectionResult {
	return protocol.NewUnavailableDetectionResult()
}

// Provider is the abstraction of a protocol to detect public IP addresses.
type Provider interface {
	Name() string
	// Name gives the name of the protocol.

	IsExplicitEmpty() bool
	// IsExplicitEmpty reports whether the provider intentionally manages the
	// requested family to an empty result set when detection succeeds.

	GetRawData(
		ctx context.Context, ppfmt pp.PP, ipFamily ipnet.Family, defaultPrefixLen int,
	) (result DetectionResult, likelyUnsupportedFamily bool)
	// GetRawData gets the detection-phase raw data for the requested managed network family.
	// defaultPrefixLen is the shared product default used by providers that need
	// to lift bare detected addresses into raw data.
	//
	// Contract:
	// - when Available is true:
	//   - each returned raw entry is valid and matches ipFamily
	//   - providers that lift bare addresses preserve the observed address bits
	//     while using defaultPrefixLen as their lifted prefix length
	//   - the slice is sorted by [ipnet.RawEntry.Compare] and deduplicated so
	//     callers can treat it as a deterministic set
	// - dynamic providers use Available=false when they cannot produce a usable
	//   raw-data set for the requested family
	// - explicit-empty modes use Available=true with an empty list
	//
	// likelyUnsupportedFamily is true only when detection failed with evidence
	// that the local network may lack support for ipFamily. A failure using
	// a different transport family provides no such evidence. False makes
	// no claim about connectivity.
}

// StaticProvider is a Provider whose raw data is fixed at configuration time
// and never changes across runs. This is distinct from the per-run "known"
// state of GetRawData: every provider, including dynamic ones, reports a
// known-or-unavailable result each run, whereas only a StaticProvider exposes
// raw data settled before any detection round.
//
// Implementations return entries already normalized, sorted, and deduplicated
// for their family (see NewStatic), so callers may trust the result without
// revalidation.
type StaticProvider interface {
	Provider

	// StaticRawData returns the configuration-time raw data, fixed across runs.
	// It is a pure accessor: no context, no IO, no detection round (contrast
	// GetRawData). The returned slice is a defensive clone the caller may freely
	// mutate; it is already normalized, sorted, and deduplicated for the
	// provider's family.
	StaticRawData() []ipnet.RawEntry
}

// Name gets the protocol name. It returns "none" for nil.
func Name(p Provider) string {
	if p == nil {
		return "none"
	}

	return p.Name()
}

// CloseIdleConnections closes all idle (keep-alive) connections after the detection.
// This is to prevent some lingering TCP connections from disturbing the IP detection.
func CloseIdleConnections() {
	protocol.CloseIdleConnections()
}
