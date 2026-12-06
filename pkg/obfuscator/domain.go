package obfuscator

import (
	"bytes"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/openshift/must-gather-clean/pkg/schema"
)

const (
	// the domain name itself is matched case-insensitively: DNS names are, and Kerberos realms are usually written in upper case.
	domainPattern                      = `([a-zA-Z0-9\.]*\.)?((?i:%s))`
	obfuscatedTemplate                 = "domain%010d"
	staticDomainReplacement            = "obfuscated.com"
	maximumSupportedObfuscationDomains = 9999999999
)

type domainObfuscator struct {
	ReplacementTracker
	domainPatterns []domainMatcher
	obfsGenerator  generator
}

type domainMatcher struct {
	*regexp.Regexp
	// literal is the lower-cased domain name when every match of the pattern contains it (in any case), empty otherwise.
	literal []byte
}

func (d *domainObfuscator) Path(s string) string {
	return d.replaceDomains(s)
}

func (d *domainObfuscator) Contents(s string) string {
	return d.replaceDomains(s)
}

func (d *domainObfuscator) replaceDomains(input string) string {
	output := input
	bufPtr := lowerBufferPool.Get().(*[]byte)
	defer lowerBufferPool.Put(bufPtr)
	lowered := appendLowerASCII((*bufPtr)[:0], output)
	for _, p := range d.domainPatterns {
		if p.literal != nil && !bytes.Contains(lowered, p.literal) {
			continue
		}
		before := output
		output = p.ReplaceAllStringFunc(output, func(match string) string {
			groups := p.FindStringSubmatch(match)
			if len(groups) != 3 {
				return match
			}
			// the same domain gets the same replacement, however it is spelled
			baseDomain := strings.ToLower(groups[2])
			subDomain := groups[1]
			obfuscatedBaseDomain := d.obfsGenerator.generateReplacement(baseDomain, match, 1, d.ReplacementTracker)
			if subDomain != "" {
				return fmt.Sprintf("%s%s", subDomain, obfuscatedBaseDomain)
			}
			return obfuscatedBaseDomain
		})
		if output != before {
			lowered = appendLowerASCII(lowered[:0], output)
		}
	}
	*bufPtr = lowered
	return output
}

var lowerBufferPool = sync.Pool{New: func() interface{} {
	b := make([]byte, 0, 1024)
	return &b
}}

// appendLowerASCII appends s to dst with the ASCII upper case letters turned to lower case, all other bytes are kept.
func appendLowerASCII(dst []byte, s string) []byte {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		dst = append(dst, c)
	}
	return dst
}

func NewDomainObfuscator(domains []string, replacementType schema.ObfuscateReplacementType, tracker ReplacementTracker) (ReportingObfuscator, error) {
	if len(domains) == 0 {
		return nil, fmt.Errorf("no domainNames supplied for the obfuscation type: Domain")
	}
	patterns := make([]domainMatcher, len(domains))
	for i, d := range domains {
		dd := strings.ReplaceAll(d, ".", "\\.")
		p, err := regexp.Compile(fmt.Sprintf(domainPattern, dd))
		if err != nil {
			return nil, fmt.Errorf("failed to generate regex for domain %s: %w", d, err)
		}
		patterns[i] = domainMatcher{Regexp: p}
		if regexp.QuoteMeta(d) == dd {
			patterns[i].literal = appendLowerASCII(nil, d)
		}
	}

	// we are sorting descending to always match the most specific pattern first
	sort.Slice(patterns, func(i, j int) bool {
		return len(patterns[i].String()) > len(patterns[j].String())
	})

	// creating a new generator object
	generator, err := newGenerator(obfuscatedTemplate, staticDomainReplacement, maximumSupportedObfuscationDomains, replacementType)
	if err != nil {
		return nil, err
	}
	return &domainObfuscator{
		ReplacementTracker: tracker,
		domainPatterns:     patterns,
		obfsGenerator:      *generator,
	}, nil
}
