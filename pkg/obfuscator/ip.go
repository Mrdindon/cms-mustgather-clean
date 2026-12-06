package obfuscator

import (
	"net"
	"regexp"
	"strings"

	"github.com/openshift/must-gather-clean/pkg/schema"
)

const (
	obfuscatedStaticIPv4 = "xxx.xxx.xxx.xxx"
	obfuscatedStaticIPv6 = "xxxx:xxxx:xxxx:xxxx:xxxx:xxxx:xxxx:xxxx"

	maximumSupportedObfuscationsIP = 9999999999
	// there are 2^32 (4,294,967,296) addresses in total, we can support that with 10 characters
	consistentIPv4Template = "x-ipv4-%010d-x"
	// there are 2^128 possible v6 IPs, but we keep them down to the same amount as the v4s.
	// must-gathers today don't have any v6 IPs in them yet, so this should be enough to be future-proof
	consistentIPv6Template = "x-ipv6-%010d-x"
)

var (
	ipv4re = `(([1-9]|[1-9][0-9]|1[0-9]{2}|2[0-4][0-9]|25[0-5])[.]([0-9]|[1-9][0-9]|1[0-9]{2}|2[0-4][0-9]|25[0-5])[.]([0-9]|[1-9][0-9]|1[0-9]{2}|2[0-4][0-9]|25[0-5])[.]|([1-9]|[1-9][0-9]|1[0-9]{2}|2[0-4][0-9]|25[0-5])[_-]([0-9]|[1-9][0-9]|1[0-9]{2}|2[0-4][0-9]|25[0-5])[_-]([0-9]|[1-9][0-9]|1[0-9]{2}|2[0-4][0-9]|25[0-5])[_-])([0-9]|[1-9][0-9]|1[0-9]{2}|2[0-4][0-9]|25[0-5]){1,3}`
	// ipv6re is not perfect. it can still catch words like :face:bad as a valid ipv6 address
	ipv6re      = `(([a-f0-9]{0,4}[:]){1,8}([0-9a-fA-F]{1,4}|::)+)`
	ipv6Pattern = regexp.MustCompile(ipv6re)
	ipv4Pattern = regexp.MustCompile(ipv4re)
	excludedIPs = map[string]struct{}{
		"127.0.0.1": {},
		"0.0.0.0":   {},
		"::1":       {},
	}
)

type ipObfuscator struct {
	ReplacementTracker
	replacements []replacementGenerator
}

type replacementGenerator struct {
	pattern   *regexp.Regexp
	generator *generator
	// class contains every byte the pattern can match, candidate cheaply rules out runs of these bytes.
	class     *byteClass
	candidate func(run string) bool
}

var (
	ipv4Class = newByteClass(digitChars + "._-")
	ipv6Class = newByteClass(hexChars + ":")
)

// isIPv4Candidate requires the length of the shortest IPv4 address (1.1.1.1) and its three separators, which rules
// out the dates, versions and counters that make up most of the digit runs of a must-gather.
func isIPv4Candidate(run string) bool {
	if len(run) < 7 {
		return false
	}
	separators := 0
	for i := 0; i < len(run); i++ {
		if c := run[i]; c == '.' || c == '_' || c == '-' {
			separators++
			if separators == 3 {
				return true
			}
		}
	}
	return false
}

// isIPv6Candidate requires the colon every match of the IPv6 pattern has.
func isIPv6Candidate(run string) bool {
	return len(run) >= 2 && strings.IndexByte(run, ':') >= 0
}

func (o *ipObfuscator) Path(s string) string {
	return o.replace(s)
}

func (o *ipObfuscator) Contents(s string) string {
	return o.replace(s)
}

func (o *ipObfuscator) replace(s string) string {
	output := s
	for _, r := range o.replacements {
		output = replaceAllInRuns(output, r.class, r.candidate, r.pattern, func(m string) string {
			if _, ok := excludedIPs[m]; ok {
				return m
			}
			cleaned := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(m, "_", "."), "-", "."))
			if ip := net.ParseIP(cleaned); ip != nil {
				return r.generator.generateReplacement(cleaned, m, 1, o.ReplacementTracker)
			}
			return m
		})
	}
	return output
}

func NewIPObfuscator(replacementType schema.ObfuscateReplacementType, tracker ReplacementTracker) (ReportingObfuscator, error) {
	genIPv4, err := newGenerator(consistentIPv4Template, obfuscatedStaticIPv4, maximumSupportedObfuscationsIP, replacementType)
	if err != nil {
		return nil, err
	}
	genIPv6, err := newGenerator(consistentIPv6Template, obfuscatedStaticIPv6, maximumSupportedObfuscationsIP, replacementType)
	if err != nil {
		return nil, err
	}
	return &ipObfuscator{
		ReplacementTracker: tracker,
		replacements: []replacementGenerator{
			{pattern: ipv4Pattern, generator: genIPv4, class: ipv4Class, candidate: isIPv4Candidate},
			{pattern: ipv6Pattern, generator: genIPv6, class: ipv6Class, candidate: isIPv6Candidate},
		},
	}, nil
}
