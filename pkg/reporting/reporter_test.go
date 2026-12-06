package reporting

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/openshift/must-gather-clean/pkg/obfuscator"
	"github.com/openshift/must-gather-clean/pkg/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestReportingHappyPath(t *testing.T) {
	pattern := "random-pattern"
	config := &schema.SchemaJson{
		Config: schema.SchemaJsonConfig{
			Obfuscate: []schema.Obfuscate{
				{
					DomainNames: []string{"sample-domain.com", "example-domain.com"},
					Target:      schema.ObfuscateTargetAll,
					Type:        schema.ObfuscateTypeDomain,
				},
			},
			Omit: []schema.Omit{
				{
					Type:    schema.OmitTypeFile,
					Pattern: &pattern,
				},
			},
		},
	}
	r := NewSimpleReporter(config)
	r.CollectOmitterReport([]string{"some path"})
	multiObfuscator := obfuscator.NewMultiObfuscator([]obfuscator.ReportingObfuscator{
		obfuscator.NoopObfuscator{Replacements: map[string]string{
			"this": "that",
		}},
		obfuscator.NoopObfuscator{Replacements: map[string]string{
			"another": "something",
		}},
	})
	r.CollectObfuscatorReport(multiObfuscator.ReportPerObfuscator())

	tmpInputDir, err := os.MkdirTemp("", "reporter-*")
	require.NoError(t, err)
	defer func() {
		_ = os.RemoveAll(tmpInputDir)
	}()

	reportFile := filepath.Join(tmpInputDir, "report.yaml")
	err = r.WriteReport(reportFile)
	require.NoError(t, err)

	assertReportMatches(t, reportFile, Report{
		Replacements: [][]Replacement{
			{Replacement{Canonical: "this", ReplacedWith: "that", Occurrences: []Occurrence{{Original: "this", Count: 1}}}},
			{Replacement{Canonical: "another", ReplacedWith: "something", Occurrences: []Occurrence{{Original: "another", Count: 1}}}},
		},
		Omissions: []string{"some path"},
		Config:    config.Config,
	})
}

func assertReportMatches(t *testing.T, file string, expectedReport Report) {
	bytes, err := os.ReadFile(file)
	require.NoError(t, err)

	actualReport := &Report{}
	err = yaml.Unmarshal(bytes, actualReport)
	require.NoError(t, err)

	assert.Equal(t, expectedReport.Omissions, actualReport.Omissions)
	assert.Equal(t, expectedReport.Replacements, actualReport.Replacements)
	assert.Equal(t, expectedReport.Config, actualReport.Config)
}

func TestReportIsSorted(t *testing.T) {
	r := NewSimpleReporter(&schema.SchemaJson{Config: schema.SchemaJsonConfig{Obfuscate: []schema.Obfuscate{{}}}})
	r.CollectOmitterReport([]string{"c", "a"})
	r.CollectOmitterReport([]string{"b"})
	r.CollectObfuscatorReport([]obfuscator.ReplacementReport{{Replacements: []obfuscator.Replacement{
		{Canonical: "2", ReplacedWith: "x", Counter: map[string]uint{"2-b": 1, "2-c": 2, "2-a": 3}},
		{Canonical: "3", ReplacedWith: "y", Counter: map[string]uint{"3": 1}},
		{Canonical: "1", ReplacedWith: "z", Counter: map[string]uint{"1": 1}},
	}}})

	reportFile := filepath.Join(t.TempDir(), "report.yaml")
	require.NoError(t, r.WriteReport(reportFile))

	bytes, err := os.ReadFile(reportFile)
	require.NoError(t, err)
	actualReport := &Report{}
	require.NoError(t, yaml.Unmarshal(bytes, actualReport))

	assert.Equal(t, []string{"a", "b", "c"}, actualReport.Omissions)
	assert.Equal(t, [][]Replacement{{
		{Canonical: "1", ReplacedWith: "z", Occurrences: []Occurrence{{Original: "1", Count: 1}}},
		{Canonical: "2", ReplacedWith: "x", Occurrences: []Occurrence{{Original: "2-a", Count: 3}, {Original: "2-b", Count: 1}, {Original: "2-c", Count: 2}}},
		{Canonical: "3", ReplacedWith: "y", Occurrences: []Occurrence{{Original: "3", Count: 1}}},
	}}, actualReport.Replacements)
}
