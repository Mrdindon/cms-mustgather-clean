package obfuscator

import (
	"fmt"
	"regexp"
	"strings"
)

type regexObfuscator struct {
	ReplacementTracker
	pattern *regexp.Regexp
	// literal is contained in every match of the pattern, empty if unknown.
	literal string
}

func (r *regexObfuscator) Path(s string) string {
	return r.replace(s)
}

func (r *regexObfuscator) Contents(s string) string {
	return r.replace(s)
}

func (r *regexObfuscator) replace(input string) string {
	if r.literal != "" && !strings.Contains(input, r.literal) {
		return input
	}
	return r.pattern.ReplaceAllStringFunc(input, func(m string) string {
		replacement := strings.Repeat("x", len(m))
		r.GenerateIfAbsent(m, m, 1, func() string {
			return replacement
		})
		return replacement
	})
}

func NewRegexObfuscator(pattern string, tracker ReplacementTracker) (ReportingObfuscator, error) {
	regex, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("pattern %s is invalid: %w", pattern, err)
	}
	return &regexObfuscator{
		pattern:            regex,
		literal:            requiredLiteral(pattern),
		ReplacementTracker: tracker,
	}, nil
}
