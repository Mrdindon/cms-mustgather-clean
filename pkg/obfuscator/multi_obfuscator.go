package obfuscator

type MultiObfuscator struct {
	obfuscators []ReportingObfuscator
}

func (m *MultiObfuscator) Path(s string) string {
	for _, obfuscator := range m.obfuscators {
		s = obfuscator.Path(s)
	}

	return s
}

func (m *MultiObfuscator) Contents(s string) string {
	for _, obfuscator := range m.obfuscators {
		s = obfuscator.Contents(s)
	}

	return s
}

func (m *MultiObfuscator) NewContentStream() func(string) string {
	streams := make([]func(string) string, len(m.obfuscators))
	stateful := false
	for i, obfuscator := range m.obfuscators {
		if stream, ok := obfuscator.(StreamObfuscator); ok {
			streams[i] = stream.NewContentStream()
			stateful = true
		} else {
			streams[i] = obfuscator.Contents
		}
	}
	if !stateful {
		return m.Contents
	}

	return func(s string) string {
		for _, stream := range streams {
			s = stream(s)
		}
		return s
	}
}

// IsEmpty returns true when there is no obfuscator at all, i.e. Path and Contents return their input.
func (m *MultiObfuscator) IsEmpty() bool {
	return len(m.obfuscators) == 0
}

func (m *MultiObfuscator) Report() ReplacementReport {
	var replacements []Replacement
	for _, obfuscator := range m.obfuscators {
		report := obfuscator.Report()
		replacements = append(replacements, report.Replacements...)
	}

	return ReplacementReport{Replacements: replacements}
}

func (m *MultiObfuscator) ReportPerObfuscator() []ReplacementReport {
	var multiReport []ReplacementReport
	for i := range m.obfuscators {
		multiReport = append(multiReport, m.obfuscators[i].Report())
	}

	return multiReport
}

func NewMultiObfuscator(o []ReportingObfuscator) *MultiObfuscator {
	return &MultiObfuscator{obfuscators: o}
}
