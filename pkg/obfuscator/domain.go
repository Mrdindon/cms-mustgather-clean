package obfuscator

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/openshift/must-gather-clean/pkg/schema"
)

const (
	domainPattern                      = `([a-zA-Z0-9\.]*\.)?(%s)`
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
	// literal is the domain name itself when it is contained verbatim in every match of the pattern, empty otherwise.
	literal string
}

func (d *domainObfuscator) Path(s string) string {
	return d.replaceDomains(s)
}

func (d *domainObfuscator) Contents(s string) string {
	return d.replaceDomains(s)
}

func (d *domainObfuscator) replaceDomains(input string) string {
	output := input
	for _, p := range d.domainPatterns {
		if p.literal != "" && !strings.Contains(output, p.literal) {
			continue
		}
		output = p.ReplaceAllStringFunc(output, func(match string) string {
			groups := p.FindStringSubmatch(match)
			if len(groups) != 3 {
				return match
			}
			baseDomain := groups[2]
			subDomain := groups[1]
			obfuscatedBaseDomain := d.obfsGenerator.generateReplacement(baseDomain, match, 1, d.ReplacementTracker)
			if subDomain != "" {
				return fmt.Sprintf("%s%s", subDomain, obfuscatedBaseDomain)
			}
			return obfuscatedBaseDomain
		})
	}
	return output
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
			patterns[i].literal = d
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
