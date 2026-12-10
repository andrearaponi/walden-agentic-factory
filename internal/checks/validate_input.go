// Package checks implements delivery preflight checks (factory preflight),
// CI-version Walden validation (factory validate-ci), input validators, and
// pure-Go OpenTelemetry spool record version 1 emission.
package checks

import "regexp"

var (
	featureNameRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	versionCharRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
)

// ValidFeatureName reports whether s matches ^[a-z0-9]+(-[a-z0-9]+)*$.
func ValidFeatureName(s string) bool {
	return featureNameRe.MatchString(s)
}

// ValidVersion reports whether s is a non-empty version token that does not
// start with '-', is not "." or "..", and uses only [A-Za-z0-9._-].
func ValidVersion(s string) bool {
	if s == "" || s == "." || s == ".." || s[0] == '-' {
		return false
	}
	return versionCharRe.MatchString(s)
}
