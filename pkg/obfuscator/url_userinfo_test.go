package obfuscator

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestURLUserinfoObfuscator(t *testing.T) {
	o := NewURLUserinfoObfuscator()
	for _, tc := range []struct {
		name   string
		input  string
		output string
	}{
		{
			name:   "http proxy with credentials",
			input:  "httpProxy: http://proxy-user:secret@proxy.example.com:3128",
			output: "httpProxy: http://proxy-user:****@proxy.example.com:3128",
		},
		{
			name:   "password with special characters",
			input:  "httpsProxy: https://proxy-user:S3!cr$t%40:x@proxy.example.com:3128",
			output: "httpsProxy: https://proxy-user:****@proxy.example.com:3128",
		},
		{
			name:   "url without credentials",
			input:  "httpProxy: http://proxy.example.com:3128",
			output: "httpProxy: http://proxy.example.com:3128",
		},
		{
			name:   "several urls",
			input:  "http://a:p1@h1:1 https://b:p2@h2:2",
			output: "http://a:****@h1:1 https://b:****@h2:2",
		},
		{
			name:   "quoted json value",
			input:  `{"name":"HTTP_PROXY","value":"http://a:p1@h1:1"}`,
			output: `{"name":"HTTP_PROXY","value":"http://a:****@h1:1"}`,
		},
		{
			name:   "port followed by an unrelated at sign",
			input:  "GET http://host:8080 from user@example.com",
			output: "GET http://host:8080 from user@example.com",
		},
		{
			name:   "at sign in the path",
			input:  "http://host:8080/path@x",
			output: "http://host:8080/path@x",
		},
		{
			name:   "no url",
			input:  "user@example.com logged in",
			output: "user@example.com logged in",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.output, o.Contents(tc.input))
			assert.Equal(t, tc.output, o.Path(tc.input))
		})
	}
	assert.Empty(t, o.Report().Replacements)
}
