package obfuscator

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/openshift/must-gather-clean/pkg/schema"
)

func TestDomainObfuscatorIgnoresCase(t *testing.T) {
	for _, tc := range []struct {
		name    string
		domains []string
		input   string
		output  string
	}{
		{name: "lower case", domains: []string{"example.com"}, input: "host api.example.com up", output: "host api.domain0000000001 up"},
		{name: "upper case", domains: []string{"example.com"}, input: "realm API.EXAMPLE.COM up", output: "realm API.domain0000000001 up"},
		{name: "mixed case", domains: []string{"example.com"}, input: "host api.Example.Com up", output: "host api.domain0000000001 up"},
		{name: "upper case in the configuration", domains: []string{"EXAMPLE.com"}, input: "host example.com up", output: "host domain0000000001 up"},
		{
			name:    "one replacement for all spellings",
			domains: []string{"example.com"},
			input:   "example.com EXAMPLE.COM Example.com",
			output:  "domain0000000001 domain0000000001 domain0000000001",
		},
		{
			name:    "most specific domain first, in any case",
			domains: []string{"example.com", "sub.example.com"},
			input:   "a.SUB.EXAMPLE.COM b.example.com",
			output:  "a.domain0000000001 b.domain0000000002",
		},
		{name: "other domain", domains: []string{"example.com"}, input: "host api.EXAMPLE.ORG up", output: "host api.EXAMPLE.ORG up"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o, err := NewDomainObfuscator(tc.domains, schema.ObfuscateReplacementTypeConsistent, NewSimpleTracker())
			require.NoError(t, err)
			assert.Equal(t, tc.output, o.Contents(tc.input))
		})
	}
}

func TestDomainObfuscatorConcurrentUse(t *testing.T) {
	o, err := NewDomainObfuscator([]string{"example.com", "example.org"}, schema.ObfuscateReplacementTypeStatic, NewSimpleTracker())
	require.NoError(t, err)
	done := make(chan struct{})
	for i := 0; i < 8; i++ {
		go func() {
			defer func() { done <- struct{}{} }()
			for j := 0; j < 1000; j++ {
				assert.Equal(t, "a.obfuscated.com and B.obfuscated.com", o.Contents("a.example.com and B.EXAMPLE.ORG"))
				assert.Equal(t, "nothing here", o.Contents("nothing here"))
			}
		}()
	}
	for i := 0; i < 8; i++ {
		<-done
	}
}
