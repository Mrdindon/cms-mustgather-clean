package obfuscator

import (
	"regexp"
	"strings"
)

const urlUserinfoPasswordReplacement = "****"

// urlUserinfoPasswordPattern matches user:password@ after the scheme of a URL (http, https, socks5, etc.).
// Neither the user nor the password can contain whitespace: a URL does not, and this keeps the pattern from
// running from the port of one URL to an unrelated '@' further down the line.
var urlUserinfoPasswordPattern = regexp.MustCompile(`(://[^:/@\s]+:)([^@/\s]+)(@)`)

// urlUserinfoObfuscator masks the password of URLs that carry credentials, like the proxy URLs of a Proxy resource.
// The passwords are not tracked, to keep them out of the report.
type urlUserinfoObfuscator struct{}

func (u *urlUserinfoObfuscator) Path(s string) string {
	return u.replace(s)
}

func (u *urlUserinfoObfuscator) Contents(s string) string {
	return u.replace(s)
}

func (u *urlUserinfoObfuscator) Report() ReplacementReport {
	return ReplacementReport{}
}

func (u *urlUserinfoObfuscator) replace(input string) string {
	// every match contains both, most lines have neither
	if !strings.Contains(input, "://") || !strings.Contains(input, "@") {
		return input
	}
	return urlUserinfoPasswordPattern.ReplaceAllString(input, "${1}"+urlUserinfoPasswordReplacement+"${3}")
}

func NewURLUserinfoObfuscator() ReportingObfuscator {
	return &urlUserinfoObfuscator{}
}
