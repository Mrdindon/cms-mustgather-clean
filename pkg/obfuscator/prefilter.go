package obfuscator

import (
	"regexp"
	"regexp/syntax"
	"strings"
	"unicode"
)

// The Go regexp engine has no DFA: a pattern that does not start with a literal is tried at every byte of the input.
// On must-gather data, the vast majority of lines contain nothing to obfuscate, so the helpers in this file cheaply
// narrow down where a pattern can possibly match before the regexp engine is involved. They never change what is
// matched: they only skip input in which a match is impossible.

// byteClass is a set of bytes.
type byteClass [256]bool

func newByteClass(chars string) *byteClass {
	c := &byteClass{}
	for i := 0; i < len(chars); i++ {
		c[chars[i]] = true
	}
	return c
}

const (
	digitChars = "0123456789"
	hexChars   = digitChars + "abcdefABCDEF"
)

// replaceAllInRuns behaves like pattern.ReplaceAllStringFunc(s, repl) for patterns which satisfy all of:
//   - every byte of every possible match is a member of class,
//   - the pattern never matches the empty string,
//   - the pattern has no assertion that looks outside the match (^, $, \b, \B, \A, \z).
//
// Under these conditions a match can't cross the border of a maximal run of class bytes, and matching a run in
// isolation yields the same matches as matching the whole input. Only the runs accepted by candidate are handed
// to the regexp engine. The input is returned as-is (without allocating) when nothing was replaced.
func replaceAllInRuns(s string, class *byteClass, candidate func(run string) bool, pattern *regexp.Regexp, repl func(string) string) string {
	var out strings.Builder
	copied := 0
	for i := 0; i < len(s); {
		if !class[s[i]] {
			i++
			continue
		}
		start := i
		for i < len(s) && class[s[i]] {
			i++
		}
		run := s[start:i]
		if !candidate(run) {
			continue
		}
		replaced := pattern.ReplaceAllStringFunc(run, repl)
		if replaced == run {
			continue
		}
		out.WriteString(s[copied:start])
		out.WriteString(replaced)
		copied = i
	}
	if copied == 0 {
		return s
	}
	out.WriteString(s[copied:])
	return out.String()
}

// requiredLiteral returns a string that is part of every match of the given pattern, or "" when none can be
// determined. A caller can skip the regexp engine for any input which does not contain it.
func requiredLiteral(pattern string) string {
	re, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return ""
	}
	return requiredLiteralOf(re)
}

func requiredLiteralOf(re *syntax.Regexp) string {
	switch re.Op {
	case syntax.OpLiteral:
		if re.Flags&syntax.FoldCase != 0 {
			for _, r := range re.Rune {
				if unicode.SimpleFold(r) != r {
					return ""
				}
			}
		}
		return string(re.Rune)
	case syntax.OpCapture, syntax.OpPlus:
		return requiredLiteralOf(re.Sub[0])
	case syntax.OpRepeat:
		if re.Min >= 1 {
			return requiredLiteralOf(re.Sub[0])
		}
	case syntax.OpConcat:
		longest := ""
		for _, sub := range re.Sub {
			if l := requiredLiteralOf(sub); len(l) > len(longest) {
				longest = l
			}
		}
		return longest
	}
	return ""
}
