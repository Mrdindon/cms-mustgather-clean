package obfuscator

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/openshift/must-gather-clean/pkg/schema"
)

const (
	pemLine1 = "MIIDUTCCAjmgAwIBAgIIOS14puLkHMQwDQYJKoZIhvcNAQELBQAwNjE0MDIGA1UE"
	pemLine2 = "Awwrb3BlbnNoaWZ0LXNlcnZpY2Utc2VydmluZy1zaWduZXJAMTYzMTYxMjI2MTAe"
	pemLast  = "9QhCHFZHZ6S80SH/6dzo12OsOlAPekGczfM4dAWk+d4ywlMEVA=="
)

func x(n int) string {
	return strings.Repeat("x", n)
}

func obfuscateLines(o Obfuscator, input string) string {
	stream := o.(StreamObfuscator).NewContentStream()
	var out strings.Builder
	for _, line := range strings.SplitAfter(input, "\n") {
		out.WriteString(stream(line))
	}
	return out.String()
}

func TestPEMObfuscatorStream(t *testing.T) {
	for _, tc := range []struct {
		name     string
		input    string
		expected string
	}{
		{
			name: "yaml block scalar",
			input: "data:\n  ca.crt: |\n    -----BEGIN CERTIFICATE-----\n    " + pemLine1 + "\n    " + pemLine2 + "\n    " + pemLast +
				"\n    -----END CERTIFICATE-----\n  other: " + pemLine1 + "\n",
			expected: "data:\n  ca.crt: |\n    -----BEGIN CERTIFICATE-----\n    " + x(64) + "\n    " + x(64) + "\n    " + x(len(pemLast)) +
				"\n    -----END CERTIFICATE-----\n  other: " + pemLine1 + "\n",
		},
		{
			name: "chain of two blocks, windows line ends",
			input: "-----BEGIN CERTIFICATE-----\r\n" + pemLine1 + "\r\n-----END CERTIFICATE-----\r\n" +
				"-----BEGIN RSA PRIVATE KEY-----\r\n" + pemLine2 + "\r\n-----END RSA PRIVATE KEY-----\r\nkind: Pod\r\n",
			expected: "-----BEGIN CERTIFICATE-----\r\n" + x(64) + "\r\n-----END CERTIFICATE-----\r\n" +
				"-----BEGIN RSA PRIVATE KEY-----\r\n" + x(64) + "\r\n-----END RSA PRIVATE KEY-----\r\nkind: Pod\r\n",
		},
		{
			name: "legacy headers",
			input: "-----BEGIN RSA PRIVATE KEY-----\nProc-Type: 4,ENCRYPTED\nDEK-Info: AES-256-CBC,0123456789ABCDEF\n\n" +
				pemLine1 + "\n" + pemLast + "\n-----END RSA PRIVATE KEY-----\n",
			expected: "-----BEGIN RSA PRIVATE KEY-----\nProc-Type: 4,ENCRYPTED\nDEK-Info: AES-256-CBC,0123456789ABCDEF\n\n" +
				x(64) + "\n" + x(len(pemLast)) + "\n-----END RSA PRIVATE KEY-----\n",
		},
		{
			name:     "single line, as in json",
			input:    `{"ca":"-----BEGIN CERTIFICATE-----\n` + pemLine1 + `\n-----END CERTIFICATE-----\n","kind":"Pod"}` + "\n",
			expected: `{"ca":"-----BEGIN CERTIFICATE-----` + x(2+64+2) + `-----END CERTIFICATE-----\n","kind":"Pod"}` + "\n",
		},
		{
			name: "two blocks on a single line",
			input: `-----BEGIN CERTIFICATE-----\n` + pemLine1 + `\n-----END CERTIFICATE-----\n` +
				`-----BEGIN CERTIFICATE-----\n` + pemLine2 + `\n-----END CERTIFICATE-----`,
			expected: `-----BEGIN CERTIFICATE-----` + x(68) + `-----END CERTIFICATE-----\n` +
				`-----BEGIN CERTIFICATE-----` + x(68) + `-----END CERTIFICATE-----`,
		},
		{
			name:     "single line cut before its end",
			input:    `log: "-----BEGIN CERTIFICATE-----\n` + pemLine1 + `\n` + pemLine2 + "\nkind: Pod\n",
			expected: `log: "-----BEGIN CERTIFICATE-----\n` + x(64) + `\n` + x(64) + "\nkind: Pod\n",
		},
		{
			name:     "base64 encoded",
			input:    "  caBundle: LS0tLS1CRUdJTiBDRVJUSUZJQ0FURS0tLS0tCk1JSURVVENDQWpt==\n  name: LS0tLS1CRUdJTi\n",
			expected: "  caBundle: LS0tLS1CRUdJTi" + x(40) + "\n  name: LS0tLS1CRUdJTi\n",
		},
		{
			name:     "base64 prefix inside something else",
			input:    "blob: QUJDLS0tLS1CRUdJTiBDRVJUSUZJQ0FURS0tLS0tCk1J\n",
			expected: "blob: QUJDLS0tLS1CRUdJTiBDRVJUSUZJQ0FURS0tLS0tCk1J\n",
		},
		{
			name: "BEGIN line mentioned in a text is not a block",
			input: "description: must start with -----BEGIN CERTIFICATE-----\n" +
				"type: string\nComment: no\nname\nrequired:\n- spec\nAAAA\n",
			expected: "description: must start with -----BEGIN CERTIFICATE-----\n" +
				"type: string\nComment: no\nname\nrequired:\n- spec\nAAAA\n",
		},
		{
			name:     "not a BEGIN line",
			input:    "-----BEGIN -----\n" + pemLine1 + "\n-----BEGIN lower-----\n" + pemLine1 + "\n-----BEGIN CERT\n" + pemLine1 + "\n",
			expected: "-----BEGIN -----\n" + pemLine1 + "\n-----BEGIN lower-----\n" + pemLine1 + "\n-----BEGIN CERT\n" + pemLine1 + "\n",
		},
		{
			name:     "block without END stops at the first line which is no body",
			input:    "-----BEGIN CERTIFICATE-----\n" + pemLine1 + "\nkind: Pod\n" + pemLine2 + "\n",
			expected: "-----BEGIN CERTIFICATE-----\n" + x(64) + "\nkind: Pod\n" + pemLine2 + "\n",
		},
		{
			name:     "nothing to do",
			input:    "kind: Pod\nmetadata:\n  name: a\n",
			expected: "kind: Pod\nmetadata:\n  name: a\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := NewPEMObfuscator(NewSimpleTracker())
			actual := obfuscateLines(o, tc.input)
			assert.Equal(t, tc.expected, actual)
			assert.Len(t, actual, len(tc.input), "the length must be preserved")
		})
	}
}

func TestPEMObfuscatorWithoutStream(t *testing.T) {
	o := NewPEMObfuscator(NewSimpleTracker())
	// a single line is all Contents can see
	require.Equal(t, `-----BEGIN CERTIFICATE-----`+x(68)+`-----END CERTIFICATE-----`,
		o.Contents(`-----BEGIN CERTIFICATE-----\n`+pemLine1+`\n-----END CERTIFICATE-----`))
	require.Equal(t, "-----BEGIN CERTIFICATE-----\n", o.Contents("-----BEGIN CERTIFICATE-----\n"))
	require.Equal(t, pemLine1+"\n", o.Contents(pemLine1+"\n"))
	require.Equal(t, "a/-----BEGIN CERTIFICATE-----/b", o.Path("a/-----BEGIN CERTIFICATE-----/b"))
}

func TestPEMObfuscatorReport(t *testing.T) {
	o := NewPEMObfuscator(NewSimpleTracker())
	obfuscateLines(o, "-----BEGIN CERTIFICATE-----\n"+pemLine1+"\n-----END CERTIFICATE-----\n"+
		"-----BEGIN CERTIFICATE-----\n"+pemLine1+"\n-----END CERTIFICATE-----\n"+
		"-----BEGIN EC PRIVATE KEY-----\n"+pemLine1+"\n-----END EC PRIVATE KEY-----\n"+
		"caBundle: LS0tLS1CRUdJTiBDRVJU\n")
	replacementReportsMatch(t, ReplacementReport{[]Replacement{
		{Canonical: "CERTIFICATE", ReplacedWith: "x", Counter: map[string]uint{"CERTIFICATE": 2}},
		{Canonical: "EC PRIVATE KEY", ReplacedWith: "x", Counter: map[string]uint{"EC PRIVATE KEY": 1}},
		{Canonical: base64PEMLabel, ReplacedWith: "x", Counter: map[string]uint{base64PEMLabel: 1}},
	}}, o.Report())
}

func TestPEMObfuscatorThroughMultiAndTarget(t *testing.T) {
	input := "ip: 10.0.0.1\n-----BEGIN CERTIFICATE-----\n" + pemLine1 + "\n-----END CERTIFICATE-----\n"
	ip, err := NewIPObfuscator(schema.ObfuscateReplacementTypeStatic, NewSimpleTracker())
	require.NoError(t, err)

	multi := NewMultiObfuscator([]ReportingObfuscator{
		NewTargetObfuscator(schema.ObfuscateTargetFileContents, NewPEMObfuscator(NewSimpleTracker())),
		NewTargetObfuscator(schema.ObfuscateTargetAll, ip),
	})
	expected := "ip: xxx.xxx.xxx.xxx\n-----BEGIN CERTIFICATE-----\n" + x(64) + "\n-----END CERTIFICATE-----\n"
	assert.Equal(t, expected, obfuscateLines(multi, input))
	// every file starts outside of a block
	assert.Equal(t, pemLine1+"\n", obfuscateLines(multi, pemLine1+"\n"))

	pathOnly := NewMultiObfuscator([]ReportingObfuscator{
		NewTargetObfuscator(schema.ObfuscateTargetFilePath, NewPEMObfuscator(NewSimpleTracker())),
	})
	assert.Equal(t, input, obfuscateLines(pathOnly, input))
}
