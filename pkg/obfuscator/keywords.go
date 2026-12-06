package obfuscator

import (
	"sort"
	"strings"
)

type keywordsObfuscator struct {
	ReplacementTracker
	// keywords are ordered from the longest to the shortest, see NewKeywordsObfuscator.
	keywords []keywordReplacement
}

type keywordReplacement struct {
	keyword     string
	replacement string
}

func (o *keywordsObfuscator) Path(name string) string {
	return o.replace(name)
}

func (o *keywordsObfuscator) Contents(contents string) string {
	return o.replace(contents)
}

func (o *keywordsObfuscator) replace(name string) string {
	for _, k := range o.keywords {
		if cnt := strings.Count(name, k.keyword); cnt > 0 {
			_ = o.GenerateIfAbsent(k.keyword, k.keyword, uint(cnt), func() string {
				return k.replacement
			})
			name = strings.ReplaceAll(name, k.keyword, k.replacement)
		}
	}
	return name
}

// NewKeywordsObfuscator returns an Obfuscator which replace all occurrences of keys in the map
// passed to it with the value of the key.
//
// The keywords are applied from the longest to the shortest (alphabetically among equal lengths). A keyword that
// contains another one (e.g. "mycluster-x7k2p" and "mycluster") is therefore always replaced as a whole. Applying
// them in the random iteration order of the map would replace only the shorter one in some of the lines and leave
// the remainder of the longer one ("-x7k2p") in the output.
func NewKeywordsObfuscator(replacements map[string]string) ReportingObfuscator {
	tracker := NewSimpleTrackerMap(replacements)
	keywords := make([]keywordReplacement, 0, len(replacements))
	for keyword, replacement := range replacements {
		if keyword == "" {
			continue
		}
		keywords = append(keywords, keywordReplacement{keyword: keyword, replacement: replacement})
	}
	sort.Slice(keywords, func(i, j int) bool {
		if len(keywords[i].keyword) != len(keywords[j].keyword) {
			return len(keywords[i].keyword) > len(keywords[j].keyword)
		}
		return keywords[i].keyword < keywords[j].keyword
	})
	return &keywordsObfuscator{
		ReplacementTracker: tracker,
		keywords:           keywords,
	}
}
