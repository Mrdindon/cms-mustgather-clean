package obfuscator

import (
	"strings"
)

const (
	pemBeginPrefix = "-----BEGIN "
	pemEndPrefix   = "-----END "
	pemDashes      = "-----"
	// base64PEMPrefix is how the base64 encoding of anything starting with "-----BEGIN " starts.
	base64PEMPrefix = "LS0tLS1CRUdJTi"
	// base64PEMLabel is the name under which base64 encoded PEM blocks are reported.
	base64PEMLabel = "base64 encoded PEM"

	pemMask = "x"
	// maxPEMBodyLineLength is the longest line a PEM body is allowed to have (RFC 7468 asks for 64, MIME for 76).
	maxPEMBodyLineLength = 76
	// minMaskedRunLength is the length from which base64 characters following an unterminated BEGIN line are masked.
	minMaskedRunLength = 16
)

var (
	base64Class   = newByteClass(digitChars + "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ+/=")
	pemLabelClass = newByteClass(digitChars + "ABCDEFGHIJKLMNOPQRSTUVWXYZ ")
	// pemHeaders are the headers found between the BEGIN line and the body of some (mostly legacy) PEM blocks.
	pemHeaders = []string{"Proc-Type: ", "DEK-Info: ", "Comment: ", "Version: "}
)

// pemObfuscator masks the content of PEM blocks (certificates, keys, certificate requests, ...) and keeps their
// BEGIN and END lines. It finds them in three shapes:
//   - on a single line, as found in json and in logs: -----BEGIN X-----\nMIID...\n-----END X-----
//   - spanning several lines of a file, as found in yaml block scalars,
//   - base64 encoded, as in the caBundle of a webhook: LS0tLS1CRUdJTi...
//
// The second shape needs to carry state from one line to the next and is therefore only found through
// NewContentStream. The replacement is static, the length of the masked content is preserved.
type pemObfuscator struct {
	ReplacementTracker
}

func (o *pemObfuscator) Path(s string) string {
	return s
}

func (o *pemObfuscator) Contents(s string) string {
	return (&pemStream{obfuscator: o}).contents(s)
}

func (o *pemObfuscator) NewContentStream() func(string) string {
	return (&pemStream{obfuscator: o}).contents
}

func (o *pemObfuscator) report(label string) {
	o.GenerateIfAbsent(label, label, 1, func() string { return pemMask })
}

// pemStream obfuscates the lines of a single file.
type pemStream struct {
	obfuscator *pemObfuscator
	// inBlock is true between the BEGIN line of a block and its END line.
	inBlock bool
	// inHeaders is true as long as the body of the block has not started.
	inHeaders bool
}

func (s *pemStream) contents(line string) string {
	if !s.inBlock {
		return s.outsideBlock(line)
	}

	if end := strings.Index(line, pemEndPrefix); end >= 0 {
		s.inBlock = false
		before := line[:end]
		if isPEMBody(strings.TrimSpace(before)) {
			before = maskTrimmed(before)
		}
		return before + pemEndPrefix + s.outsideBlock(line[end+len(pemEndPrefix):])
	}

	trimmed := strings.TrimSpace(line)
	switch {
	case isPEMBody(trimmed):
		s.inHeaders = false
		return maskTrimmed(line)
	case s.inHeaders && (trimmed == "" || isPEMHeader(trimmed)):
		return line
	}

	// this is not the block the BEGIN line announced: leave everything that does not look like one untouched
	s.inBlock = false
	return s.outsideBlock(line)
}

func (s *pemStream) outsideBlock(line string) string {
	if strings.Contains(line, pemBeginPrefix) {
		line = s.maskBlocks(line)
	}
	if strings.Contains(line, base64PEMPrefix) {
		line = s.maskBase64Blocks(line)
	}
	return line
}

func (s *pemStream) maskBlocks(line string) string {
	var out strings.Builder
	rest := line
	for {
		begin := strings.Index(rest, pemBeginPrefix)
		if begin < 0 {
			break
		}
		labelStart := begin + len(pemBeginPrefix)
		labelEnd := labelStart
		for labelEnd < len(rest) && pemLabelClass[rest[labelEnd]] {
			labelEnd++
		}
		if labelEnd == labelStart || !strings.HasPrefix(rest[labelEnd:], pemDashes) {
			// not a BEGIN line after all
			out.WriteString(rest[:labelStart])
			rest = rest[labelStart:]
			continue
		}
		s.obfuscator.report(rest[labelStart:labelEnd])

		bodyStart := labelEnd + len(pemDashes)
		out.WriteString(rest[:bodyStart])
		rest = rest[bodyStart:]

		if end := strings.Index(rest, pemEndPrefix); end >= 0 {
			// the whole block is on this line
			out.WriteString(strings.Repeat(pemMask, end))
			rest = rest[end:]
			continue
		}

		// the block goes on in the following lines; what follows on this one is masked if it looks like its body
		out.WriteString(maskRuns(rest, base64Class, minMaskedRunLength))
		rest = ""
		s.inBlock = true
		s.inHeaders = true
	}
	out.WriteString(rest)
	return out.String()
}

func (s *pemStream) maskBase64Blocks(line string) string {
	var out strings.Builder
	rest := line
	for {
		begin := strings.Index(rest, base64PEMPrefix)
		if begin < 0 {
			break
		}
		bodyStart := begin + len(base64PEMPrefix)
		if begin > 0 && base64Class[rest[begin-1]] {
			// in the middle of something else which is base64 encoded
			out.WriteString(rest[:bodyStart])
			rest = rest[bodyStart:]
			continue
		}
		bodyEnd := bodyStart
		for bodyEnd < len(rest) && base64Class[rest[bodyEnd]] {
			bodyEnd++
		}
		if bodyEnd == bodyStart {
			out.WriteString(rest[:bodyStart])
			rest = rest[bodyStart:]
			continue
		}
		s.obfuscator.report(base64PEMLabel)
		out.WriteString(rest[:bodyStart])
		out.WriteString(strings.Repeat(pemMask, bodyEnd-bodyStart))
		rest = rest[bodyEnd:]
	}
	out.WriteString(rest)
	return out.String()
}

// isPEMBody returns true for what a line of the base64 encoded body of a PEM block looks like.
func isPEMBody(trimmed string) bool {
	if len(trimmed) == 0 || len(trimmed) > maxPEMBodyLineLength || len(trimmed)%4 != 0 {
		return false
	}
	for i := 0; i < len(trimmed); i++ {
		if !base64Class[trimmed[i]] {
			return false
		}
	}
	return true
}

func isPEMHeader(trimmed string) bool {
	for _, header := range pemHeaders {
		if strings.HasPrefix(trimmed, header) {
			return true
		}
	}
	return false
}

// maskTrimmed masks everything but the leading and trailing white space.
func maskTrimmed(s string) string {
	trimmed := strings.TrimSpace(s)
	start := strings.Index(s, trimmed)
	return s[:start] + strings.Repeat(pemMask, len(trimmed)) + s[start+len(trimmed):]
}

// maskRuns masks the runs of at least minLength bytes of the class, escape sequences are left alone.
func maskRuns(s string, class *byteClass, minLength int) string {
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
		if start > 0 && s[start-1] == '\\' {
			// the character following a backslash is part of an escape sequence such as \n
			start++
		}
		if i-start >= minLength {
			out.WriteString(s[copied:start])
			out.WriteString(strings.Repeat(pemMask, i-start))
			copied = i
		}
	}
	if copied == 0 {
		return s
	}
	out.WriteString(s[copied:])
	return out.String()
}

// NewPEMObfuscator returns an obfuscator which masks the content of PEM blocks.
func NewPEMObfuscator(tracker ReplacementTracker) ReportingObfuscator {
	return &pemObfuscator{ReplacementTracker: tracker}
}
