package protocol

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	mathrand "math/rand/v2"
	"net/http"
	"net/netip"
	"strings"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/favonia/cloudflare-ddns/internal/ipnet"
	"github.com/favonia/cloudflare-ddns/internal/pp"
)

// randUint16 generates a random uint16, possibly not cryptographically secure.
//
//nolint:gosec // A weak fallback is acceptable only after secure randomness fails.
func randUint16(ppfmt pp.PP) uint16 {
	buf := make([]byte, binary.Size(uint16(0)))
	if _, err := rand.Read(buf); err != nil {
		ppfmt.Noticef(pp.EmojiWarning, "Failed to access a cryptographically secure random number generator")
		// We couldn't access the strong PRNG, but DoH + a weak PRNG should be secure enough
		return uint16(mathrand.Uint32())
	}

	return binary.BigEndian.Uint16(buf)
}

func newDNSQuery(ppfmt pp.PP, id uint16, name string, class dnsmessage.Class) ([]byte, bool) {
	msg, err := (&dnsmessage.Message{
		Header: dnsmessage.Header{ //nolint:exhaustruct_v5
			ID:               id,
			Response:         false, // query
			OpCode:           0,     // query
			RecursionDesired: false, // no, please

			Authoritative:      false, // meaningless for queries
			Truncated:          false, // meaningless for queries
			RecursionAvailable: false, // meaningless for queries
			RCode:              0,     // meaningless for queries
		},
		Questions: []dnsmessage.Question{
			{
				Name:  dnsmessage.MustNewName(name),
				Type:  dnsmessage.TypeTXT,
				Class: class,
			},
		},
		Answers:     []dnsmessage.Resource{},
		Authorities: []dnsmessage.Resource{},
		Additionals: []dnsmessage.Resource{},
	}).Pack()
	if err != nil {
		ppfmt.Noticef(pp.EmojiError, "Failed to prepare the DNS query: %v", err)

		return nil, false
	}

	return msg, true
}

func parseDNSAnswers(ppfmt pp.PP, answers []dnsmessage.Resource, name string, class dnsmessage.Class,
) (netip.Addr, bool) {
	var invalidIP netip.Addr
	var ipString string

	for _, ans := range answers {
		if ans.Header.Name.String() != name || ans.Header.Type != dnsmessage.TypeTXT || ans.Header.Class != class {
			continue
		}

		//nolint:forcetypeassert // The header type check above guarantees TXTResource.
		for _, s := range ans.Body.(*dnsmessage.TXTResource).TXT {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}

			if ipString != "" {
				ppfmt.Noticef(pp.EmojiImpossible, "Invalid DNS response: more than one string in TXT records")
				return invalidIP, false
			}

			ipString = s
		}
	}

	if ipString == "" {
		ppfmt.Noticef(pp.EmojiImpossible, "Invalid DNS response: no TXT records or all TXT records are empty")
		return invalidIP, false
	}

	ip, err := netip.ParseAddr(ipString)
	if err != nil {
		ppfmt.Noticef(
			pp.EmojiImpossible,
			`Invalid DNS response: failed to parse the IP address in the TXT record: %s`,
			ipString,
		)
		return invalidIP, false
	}

	return ip, true
}

func parseDNSResponse(ppfmt pp.PP, r []byte, id uint16) *dnsmessage.Message {
	var msg dnsmessage.Message
	if err := msg.Unpack(r); err != nil {
		ppfmt.Noticef(pp.EmojiImpossible, "Invalid DNS response: %v", err)
		return nil
	}

	switch {
	case msg.ID != id:
		ppfmt.Noticef(pp.EmojiImpossible, "Invalid DNS response: mismatched transaction ID")
		return nil

	case !msg.Response:
		ppfmt.Noticef(pp.EmojiImpossible, "Invalid DNS response: QR was not set")
		return nil

	case msg.Truncated:
		ppfmt.Noticef(pp.EmojiImpossible, "Invalid DNS response: TC was set")
		return nil
	}

	return &msg
}

// DNSOverHTTPSParam is the parameter of a DNS-based IP provider.
type DNSOverHTTPSParam = struct {
	URL   string           // the DoH server
	Name  string           // domain name to query
	Class dnsmessage.Class // DNS class to query
}

// DNSOverHTTPS represents a generic detection protocol using DNS over HTTPS.
type DNSOverHTTPS struct {
	ProviderName string // name of the protocol
	Param        map[ipnet.Family]DNSOverHTTPSParam
	// Rejecter is an optional hook called after the IP is parsed from the DNS
	// response. If it rejects the IP, the result is treated as unavailable.
	// This allows provider-specific validation (e.g., rejecting Cloudflare
	// egress IPs) without breaking the generic protocol type.
	Rejecter       ipnet.RawIPRejecter
	ResolverName   string // Display name of the resolver, defaulting to "DNS resolver".
	RefusalHelpURL string // Optional troubleshooting link for REFUSED responses.
}

// Name of the detection protocol.
func (p DNSOverHTTPS) Name() string {
	return p.ProviderName
}

// IsExplicitEmpty reports whether the provider intentionally clears the family.
func (DNSOverHTTPS) IsExplicitEmpty() bool {
	return false
}

// GetRawData detects the IP address by DNS over HTTPS.
func (p DNSOverHTTPS) GetRawData(
	ctx context.Context, ppfmt pp.PP, ipFamily ipnet.Family, defaultPrefixLen int,
) (DetectionResult, bool) {
	param, found := p.Param[ipFamily]
	if !found {
		ppfmt.Noticef(pp.EmojiImpossible, "Unhandled IP family: %s", ipFamily.Describe())
		return NewUnavailableDetectionResult(), false
	}

	msg, unsupported := p.queryDNS(ctx, ppfmt, ipFamily, param)
	if msg == nil {
		return NewUnavailableDetectionResult(), unsupported
	}
	ip, ok := parseDNSAnswers(ppfmt, msg.Answers, param.Name, param.Class)
	if !ok {
		return NewUnavailableDetectionResult(), false
	}

	if p.Rejecter != nil {
		if accepted, reason := p.Rejecter.RejectRawIP(ip); !accepted {
			ppfmt.Noticef(pp.EmojiError, "%s", reason)
			return NewUnavailableDetectionResult(), false
		}
	}

	rawEntries, ok := NormalizeDetectedRawIPs(ppfmt, ipFamily, defaultPrefixLen, []netip.Addr{ip})
	if !ok {
		return NewUnavailableDetectionResult(), false
	}
	return NewKnownDetectionResult(rawEntries), false
}

func (p DNSOverHTTPS) queryDNS(
	ctx context.Context, ppfmt pp.PP, ipFamily ipnet.Family,
	param DNSOverHTTPSParam,
) (msg *dnsmessage.Message, unsupported bool) {
	// message ID for the DNS payloads
	id := randUint16(ppfmt)

	q, ok := newDNSQuery(ppfmt, id, param.Name, param.Class)
	if !ok {
		return nil, false
	}

	c := httpCore{ //nolint:exhaustruct_v5 // maxReadLength zero uses the default limit.
		ipFamily: ipFamily,
		url:      param.URL,
		method:   http.MethodPost,
		additionalHeaders: map[string]string{
			"Content-Type": "application/dns-message",
			"Accept":       "application/dns-message",
		},
		requestBody: bytes.NewReader(q),
	}

	body, ok, unsupported := c.getBody(ctx, ppfmt)
	if !ok {
		return nil, unsupported
	}
	msg = parseDNSResponse(ppfmt, body, id)
	if msg == nil {
		return nil, false
	}
	switch msg.RCode {
	case dnsmessage.RCodeSuccess:
		return msg, false
	case dnsmessage.RCodeRefused:
		resolver := p.ResolverName
		if resolver == "" {
			resolver = "DNS resolver"
		}
		ppfmt.Noticef(pp.EmojiError, "%s refused the %s detection query (DNS response code: REFUSED)",
			resolver, ipFamily.Describe())
		if p.RefusalHelpURL != "" {
			ppfmt.NoticeOncef(pp.MessageDOHRefused, pp.EmojiHint, "See %s for more information", p.RefusalHelpURL)
		}
		return nil, false
	default:
		ppfmt.Noticef(pp.EmojiImpossible, "Invalid DNS response: response code is %v", msg.RCode)
		return nil, false
	}
}
