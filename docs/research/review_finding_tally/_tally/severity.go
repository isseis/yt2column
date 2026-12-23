package main

// Severity is a finding's severity.
type Severity string

// The severities. SeverityNone is a finding whose severity is not counted.
const (
	SeverityCritical   Severity = "critical"
	SeverityMajor      Severity = "major"
	SeverityMinor      Severity = "minor"
	SeverityUnreadable Severity = "unreadable"
	SeverityNone       Severity = ""
)

// severityCounts counts the severities that record lines and the judgment table
// give, each finding once. A kept finding of a high-model review is already in the count of its
// done record, so it is not counted again. A relay review's findings have none.
func severityCounts(findings []Finding, counts []CountRecord) map[Severity]int {
	total := map[Severity]int{}
	for _, f := range findings {
		if f.Source != SourceHighReview {
			total[f.Severity]++
		}
	}
	for _, c := range counts {
		if c.Source == SourceHighReview {
			addCounts(total, c.Severity)
			continue
		}
		for _, n := range c.Handling {
			total[SeverityNone] += n
		}
	}
	return total
}
