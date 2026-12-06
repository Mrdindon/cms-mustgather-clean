package obfuscator

// Obfuscator is the interface which all obfuscators should implement
type Obfuscator interface {
	// Path takes a relative path (from the must-gather input root) as input and returns the obfuscated name
	Path(string) string
	// Contents takes string as input and return the obfuscated string
	Contents(string) string
}

// StreamObfuscator is optionally implemented by an Obfuscator which needs to look at more than a line at a time,
// e.g. to find something that spans several lines of a file.
type StreamObfuscator interface {
	// NewContentStream returns a function to call in place of Contents with every line of a single file, in order.
	// The function must not be used concurrently, nor for another file.
	NewContentStream() func(string) string
}

type ReportingObfuscator interface {
	Obfuscator
	// Report returns a map of words and their Replacements
	Report() ReplacementReport
}
