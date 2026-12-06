package obfuscator

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegexObfuscatorNamedGroup(t *testing.T) {
	for _, tc := range []struct {
		name    string
		pattern string
		input   string
		output  string
		report  map[string]string
	}{
		{
			name:    "yaml value keeps its key",
			pattern: `client_secret: (?P<obfuscate>\S+)`,
			input:   "  client_secret: secret-value",
			output:  "  client_secret: xxxxxxxxxxxx",
			report:  map[string]string{"secret-value": "xxxxxxxxxxxx"},
		},
		{
			name:    "json value keeps its quotes",
			pattern: `clusterID"?: ?"?(?P<obfuscate>[0-9a-f-]{36})`,
			input:   `{"clusterID":"01234567-89ab-cdef-0123-456789abcdef","other":1}`,
			output:  `{"clusterID":"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx","other":1}`,
			report:  map[string]string{"01234567-89ab-cdef-0123-456789abcdef": "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"},
		},
		{
			name:    "several matches on a line",
			pattern: `token=(?P<obfuscate>\w+)`,
			input:   "a token=abc b token=defg c",
			output:  "a token=xxx b token=xxxx c",
			report:  map[string]string{"abc": "xxx", "defg": "xxxx"},
		},
		{
			name:    "unnamed and other groups are context",
			pattern: `(?i)(user|login)=(?P<name>\w+) pass=(?P<obfuscate>\w+)`,
			input:   "User=bob pass=hunter2 end",
			output:  "User=bob pass=xxxxxxx end",
			report:  map[string]string{"hunter2": "xxxxxxx"},
		},
		{
			name:    "group that did not take part in the match",
			pattern: `key=(?:plain|(?P<obfuscate>s\w+))`,
			input:   "key=plain key=secret",
			output:  "key=plain key=xxxxxx",
			report:  map[string]string{"secret": "xxxxxx"},
		},
		{
			name:    "no match",
			pattern: `client_secret: (?P<obfuscate>\S+)`,
			input:   "nothing to see",
			output:  "nothing to see",
			report:  map[string]string{},
		},
		{
			name:    "without the named group the whole match is replaced",
			pattern: `client_secret: (\S+)`,
			input:   "client_secret: secret-value",
			output:  "xxxxxxxxxxxxxxxxxxxxxxxxxxx",
			report:  map[string]string{"client_secret: secret-value": "xxxxxxxxxxxxxxxxxxxxxxxxxxx"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o, err := NewRegexObfuscator(tc.pattern, NewSimpleTracker())
			require.NoError(t, err)
			assert.Equal(t, tc.output, o.Contents(tc.input))
			assert.Equal(t, tc.report, o.Report().AsMap())
		})
	}
}
