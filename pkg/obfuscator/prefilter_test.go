package obfuscator

import (
	"math/rand"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/openshift/must-gather-clean/pkg/schema"
)

func TestRequiredLiteral(t *testing.T) {
	for pattern, expected := range map[string]string{
		`sha256~[A-Za-z0-9_-]{20,}`:                              "sha256~",
		`[A-Za-z0-9_.-]+@1[4-9][0-9]{8}`:                         "@1",
		`[A-Za-z0-9._%+-]+@(domain[0-9]+|[a-z]+\.[a-z]{2})`:      "@",
		`(?i)\b(dc|ou)=[^,"' ]+`:                                 "=",
		`(?i)token=[a-z]+`:                                       "",
		`clusterID"?: ?"?[0-9a-f]{8}`:                            "clusterID",
		`-----BEGIN CERTIFICATE-----.*-----END CERTIFICATE-----`: "-----BEGIN CERTIFICATE-----",
		`(abc)+[0-9]`:                                            "abc",
		`(abc){2,3}`:                                             "abc",
		`(abc){0,3}def?`:                                         "de",
		`(abc)*|def`:                                             "",
		`abc|abd`:                                                "ab",
		`a?b*`:                                                   "",
		`[0-9]+`:                                                 "",
		`(`:                                                      "",
	} {
		assert.Equal(t, expected, requiredLiteral(pattern), pattern)
	}
}

// every match of a pattern must contain its required literal, otherwise the regex obfuscator would skip lines it must obfuscate.
func TestRegexObfuscatorMatchesLikePlainRegex(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	for _, pattern := range []string{
		`[A-Za-z0-9_.-]+@1[4-9][0-9]{8}`,
		`(?i)\b(dc|ou)=[^,"' ]+`,
		`[A-Za-z0-9._%+-]+@(domain[0-9]+|[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,})`,
		`(ab)+c{2,}|abd`,
		`x?y=1`,
	} {
		o, err := NewRegexObfuscator(pattern, NewSimpleTracker())
		require.NoError(t, err)
		plain := regexp.MustCompile(pattern)
		for i := 0; i < 20000; i++ {
			input := randomString(rnd, strings.Split(`abcdOUou=@1456789.,"' xy`, ""), 40)
			expected := plain.ReplaceAllStringFunc(input, func(m string) string { return strings.Repeat("x", len(m)) })
			require.Equal(t, expected, o.Contents(input), "pattern %s", pattern)
		}
	}
}

// the run based matching of IP and MAC addresses must find exactly what the patterns find in the whole line.
func TestRunMatchingIsEquivalentToPlainRegex(t *testing.T) {
	macRegex := regexp.MustCompile(`([0-9a-fA-F]{2}[:-]){5}[0-9a-fA-F]{2}`)
	mark := func(m string) string { return "<" + m + ">" }
	rnd := rand.New(rand.NewSource(1))
	for _, tc := range []struct {
		name      string
		pattern   *regexp.Regexp
		class     *byteClass
		candidate func(string) bool
		tokens    []string
	}{
		{"ipv4", ipv4Pattern, ipv4Class, isIPv4Candidate, []string{"10.", "1", "25", "0", ".", "_", "-", ":", " ", "x"}},
		{"ipv6", ipv6Pattern, ipv6Class, isIPv6Candidate, strings.Split(`01afAF::::.- g`, "")},
		{"mac", macRegex, macClass, isMacCandidate, []string{"0a:", "F0-", "9c:", "0a", "f", ":", "-", " ", "g"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := 0
			for i := 0; i < 50000; i++ {
				input := randomString(rnd, tc.tokens, 30)
				expected := tc.pattern.ReplaceAllStringFunc(input, mark)
				require.Equal(t, expected, replaceAllInRuns(input, tc.class, tc.candidate, tc.pattern, mark))
				if expected != input {
					changed++
				}
			}
			require.Greater(t, changed, 500, "the random inputs barely match, the test proves nothing")
		})
	}
}

func TestReplaceAllInRunsReturnsInputWhenUnchanged(t *testing.T) {
	input := "2021-08-10T12:34:56.123456Z no address in here, version 4.8.2-rc.1"
	o, err := NewIPObfuscator(schema.ObfuscateReplacementTypeConsistent, NewSimpleTracker())
	require.NoError(t, err)
	require.Equal(t, input, o.Contents(input))
	require.Equal(t, "a x-ipv4-0000000001-x b x-ipv6-0000000001-x c", o.Contents("a 10.0.0.1 b fe80::1 c"))
}

func randomString(rnd *rand.Rand, tokens []string, maxTokens int) string {
	var b strings.Builder
	for i := rnd.Intn(maxTokens + 1); i > 0; i-- {
		b.WriteString(tokens[rnd.Intn(len(tokens))])
	}
	return b.String()
}
