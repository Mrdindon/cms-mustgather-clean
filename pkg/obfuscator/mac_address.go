package obfuscator

import (
	"regexp"
	"strings"

	"github.com/openshift/must-gather-clean/pkg/schema"
)

const (
	// staticMacReplacement refers to a static replacement for any identified MAC address.
	staticMacReplacement = "xx:xx:xx:xx:xx:xx"
	// there are 2^32 (4,294,967,296) addresses in total, we can support that with 10 characters
	consistentMACTemplate           = "x-mac-%010d-x"
	maximumSupportedObfuscationsMAC = 9999999999
)

type macAddressObfuscator struct {
	ReplacementTracker
	regex         *regexp.Regexp
	encodedRegex  *regexp.Regexp
	obfsGenerator generator
}

func (m *macAddressObfuscator) Path(s string) string {
	return m.Contents(s)
}

var macClass = newByteClass(hexChars + ":-")

// shortest possible MAC address, e.g. 69:80:6F:E6:7C:05
const minMacLength = 17

func isMacCandidate(run string) bool {
	return len(run) >= minMacLength
}

// encodedMacClass are the bytes of a MAC address whose colons are percent-encoded, as found in URLs.
var encodedMacClass = newByteClass(hexChars + "%")

// shortest possible percent-encoded MAC address, e.g. 69%3A80%3A6F%3AE6%3A7C%3A05
const minEncodedMacLength = 27

func isEncodedMacCandidate(run string) bool {
	return len(run) >= minEncodedMacLength
}

func (m *macAddressObfuscator) Contents(s string) string {
	s = replaceAllInRuns(s, macClass, isMacCandidate, m.regex, func(mac string) string {
		match := strings.ToUpper(strings.ReplaceAll(mac, "-", ":"))
		return m.obfsGenerator.generateReplacement(match, mac, 1, m.ReplacementTracker)
	})
	if !strings.Contains(s, "%3") {
		return s
	}
	return replaceAllInRuns(s, encodedMacClass, isEncodedMacCandidate, m.encodedRegex, func(mac string) string {
		match := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(mac, "%3a", ":"), "%3A", ":"))
		// the replacement stays percent-encoded, to keep the surrounding URL valid
		return strings.ReplaceAll(m.obfsGenerator.generateReplacement(match, mac, 1, m.ReplacementTracker), ":", "%3A")
	})
}

func NewMacAddressObfuscator(replacementType schema.ObfuscateReplacementType, tracker ReplacementTracker) (ReportingObfuscator, error) {
	// this regex differs from the standard `(?:[0-9a-fA-F]([:-])?){12}`, to not match very frequently happening UUIDs in K8s
	// the main culprit is the support for squashed MACs like '69806FE67C05', which won't be supported with the below
	regex := regexp.MustCompile(`([0-9a-fA-F]{2}[:-]){5}[0-9a-fA-F]{2}`)
	// the same with percent-encoded colons, as in the query string of a URL
	encodedRegex := regexp.MustCompile(`([0-9a-fA-F]{2}%3[aA]){5}[0-9a-fA-F]{2}`)

	// creating a new generator object
	generator, err := newGenerator(consistentMACTemplate, staticMacReplacement, maximumSupportedObfuscationsMAC, replacementType)
	if err != nil {
		return nil, err
	}
	return &macAddressObfuscator{
		ReplacementTracker: tracker,
		regex:              regex,
		encodedRegex:       encodedRegex,
		obfsGenerator:      *generator,
	}, nil
}
