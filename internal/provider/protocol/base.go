// Package protocol implements all the generic protocols to detect public IP addresses.
// Generic protocols are not tied to a particular server (e.g., Cloudflare).
package protocol

import (
	"net/netip"

	"github.com/favonia/cloudflare-ddns/internal/ipnet"
	"github.com/favonia/cloudflare-ddns/internal/pp"
)

// DetectionResult carries one managed family's detection-phase raw data for a run.
//
// Runtime maps use presence to mean "managed/in scope" and absence to mean
// "out of scope". That keeps out-of-scope distinct from temporary raw-data
// unavailability without reusing nil pointers or empty slices.
type DetectionResult struct {
	// Available reports whether the raw data is known for this run.
	// When it is false, the reconciliation intent is "abort" (raw data
	// unavailable); the current algorithm preserves existing managed content.
	// See docs/design/features/reconciliation-algorithm.markdown for intent handling.
	//
	// When it is true, RawEntries stores the current deterministic raw-data carrier.
	// Each entry is an IP address with prefix length (host bits are preserved).
	// An empty list is the explicit-empty intent ("clear").
	Available  bool
	RawEntries []ipnet.RawEntry
	// QueryRefused distinguishes a DNS refusal from other detection failures
	// so the updater can give specific guidance without suggesting disabling IP.
	QueryRefused bool
}

// NewKnownDetectionResult builds the managed deterministic raw-data state.
func NewKnownDetectionResult(rawEntries []ipnet.RawEntry) DetectionResult {
	return DetectionResult{Available: true, RawEntries: rawEntries, QueryRefused: false}
}

// NewUnavailableDetectionResult builds the managed temporary-unavailability state.
func NewUnavailableDetectionResult() DetectionResult {
	return DetectionResult{Available: false, RawEntries: nil, QueryRefused: false}
}

// HasUsableRawData reports whether downstream derivation and reconciliation may proceed.
func (r DetectionResult) HasUsableRawData() bool {
	return r.Available
}

// NormalizeDetectedRawIPs validates detected addresses for one family and lifts
// them into deterministic raw entries using the given default prefix length.
func NormalizeDetectedRawIPs(
	ppfmt pp.PP, ipFamily ipnet.Family, defaultPrefixLen int, ips []netip.Addr,
) ([]ipnet.RawEntry, bool) {
	ips, ok := ipFamily.NormalizeDetectedIPs(ppfmt, ips)
	if !ok {
		return nil, false
	}
	return ipnet.LiftValidatedIPsToRawEntries(ips, defaultPrefixLen), true
}
