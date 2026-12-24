package notify

import "regexp"

var versionHeading = regexp.MustCompile(`(?m)^## v?(\d+\.\d+\.\d+)\b`)

// LatestVersion is the version of the first release heading, "" without one.
func LatestVersion(changelog string) string {
	if m := versionHeading.FindStringSubmatch(changelog); m != nil {
		return m[1]
	}
	return ""
}
