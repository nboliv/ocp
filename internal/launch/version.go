package launch

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// verifiedOpenCodeMin is the oldest OpenCode version whose isolation behavior
// was verified (see README "How the isolation works").
const verifiedOpenCodeMin = "1.18.5"

var versionPattern = regexp.MustCompile(`(?:^|\s)v?(\d+)\.(\d+)\.(\d+)(?:\s|$)`)

// OpenCodeVersion runs the binary's version command and returns its semver.
func OpenCodeVersion(bin string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "--version").CombinedOutput()
	if err != nil {
		return "", err
	}
	match := versionPattern.FindStringSubmatch(strings.TrimSpace(string(out)))
	if match == nil {
		return "", fmt.Errorf("invalid opencode version")
	}
	return strings.Join(match[1:], "."), nil
}

// NewerThanVerified reports whether version is newer than the last verified
// major/minor/patch version. Invalid versions are treated as not newer.
func NewerThanVerified(version string) bool {
	return compareVersions(version, verifiedOpenCodeMin) > 0
}

func compareVersions(a, b string) int {
	parse := func(v string) ([3]int, bool) {
		var result [3]int
		parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
		if len(parts) != len(result) {
			return result, false
		}
		for i, part := range parts {
			n, err := strconv.Atoi(part)
			if err != nil || n < 0 {
				return result, false
			}
			result[i] = n
		}
		return result, true
	}
	left, lok := parse(a)
	right, rok := parse(b)
	if !lok || !rok {
		return 0
	}
	for i := range left {
		if left[i] > right[i] {
			return 1
		}
		if left[i] < right[i] {
			return -1
		}
	}
	return 0
}
