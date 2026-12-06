package obfuscator

import (
	"fmt"
	"regexp"
	"strings"
)

// RegexObfuscateGroupName is the name of the capture group that restricts what a Regex obfuscator replaces: when the
// pattern has a group of that name, e.g. `password: (?P<obfuscate>\S+)`, only the text matched by the group is replaced
// and the remainder of the match is kept as context. Without such a group the whole match is replaced.
const RegexObfuscateGroupName = "obfuscate"

type regexObfuscator struct {
	ReplacementTracker
	pattern *regexp.Regexp
	// literal is contained in every match of the pattern, empty if unknown.
	literal string
	// groups are the indices of the capture groups named RegexObfuscateGroupName, empty to replace whole matches.
	groups []int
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
	if len(r.groups) > 0 {
		return r.replaceGroups(input)
	}
	return r.pattern.ReplaceAllStringFunc(input, r.mask)
}

func (r *regexObfuscator) mask(m string) string {
	replacement := strings.Repeat("x", len(m))
	r.GenerateIfAbsent(m, m, 1, func() string {
		return replacement
	})
	return replacement
}

// replaceGroups replaces only what the groups named RegexObfuscateGroupName matched.
func (r *regexObfuscator) replaceGroups(input string) string {
	matches := r.pattern.FindAllStringSubmatchIndex(input, -1)
	if len(matches) == 0 {
		return input
	}
	var sb strings.Builder
	sb.Grow(len(input))
	last := 0
	for _, match := range matches {
		for _, g := range r.groups {
			start, end := match[2*g], match[2*g+1]
			// the group did not take part in the match, is empty, or lies inside a group that was already replaced
			if start < last || end <= start {
				continue
			}
			sb.WriteString(input[last:start])
			sb.WriteString(r.mask(input[start:end]))
			last = end
		}
	}
	if last == 0 {
		return input
	}
	sb.WriteString(input[last:])
	return sb.String()
}

func NewRegexObfuscator(pattern string, tracker ReplacementTracker) (ReportingObfuscator, error) {
	regex, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("pattern %s is invalid: %w", pattern, err)
	}
	var groups []int
	for i, name := range regex.SubexpNames() {
		if name == RegexObfuscateGroupName {
			groups = append(groups, i)
		}
	}
	return &regexObfuscator{
		groups:             groups,
		pattern:            regex,
		literal:            requiredLiteral(pattern),
		ReplacementTracker: tracker,
	}, nil
}
