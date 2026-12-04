package updater

import (
	"strconv"
	"strings"
)

// Version is a parsed semantic version; "dev" parses as 0.0.0.
type Version struct {
	Major int
	Minor int
	Patch int
	Raw   string
}

// ParseVersion parses "vX.Y.Z", "X.Y", "X" or "dev" (case-insensitive).
// A trailing pre-release/build suffix is ignored for comparison purposes.
func ParseVersion(raw string) (Version, bool) {
	value := strings.TrimSpace(raw)
	value = strings.TrimPrefix(strings.TrimPrefix(value, "v"), "V")
	if value == "" {
		return Version{}, false
	}
	if strings.EqualFold(value, "dev") {
		return Version{Raw: raw}, true
	}
	core := value
	if idx := strings.IndexAny(core, "-+"); idx >= 0 {
		core = core[:idx]
	}
	parts := strings.Split(core, ".")
	if len(parts) > 3 {
		return Version{}, false
	}
	var numbers [3]int
	for i, part := range parts {
		number, err := strconv.Atoi(part)
		if err != nil || number < 0 {
			return Version{}, false
		}
		numbers[i] = number
	}
	return Version{Major: numbers[0], Minor: numbers[1], Patch: numbers[2], Raw: raw}, true
}

// CompareVersions returns -1 when a < b, 0 when equal and 1 when a > b.
// Unparseable versions compare as 0.0.0.
func CompareVersions(a, b string) int {
	av, _ := ParseVersion(a)
	bv, _ := ParseVersion(b)
	if av.Major != bv.Major {
		return compareInt(av.Major, bv.Major)
	}
	if av.Minor != bv.Minor {
		return compareInt(av.Minor, bv.Minor)
	}
	if av.Patch != bv.Patch {
		return compareInt(av.Patch, bv.Patch)
	}
	return 0
}

func compareInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
