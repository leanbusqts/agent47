package analyze

import (
	"sort"
	"strings"
)

// UnsupportedCompositionWarning reports a detected set of project types that
// cannot be combined automatically.
const UnsupportedCompositionWarning = "Multiple project types detected with no supported automatic composition."

// supportedCompositions is the only list of project-type pairs that can be
// combined. Detection, bundle resolution, and explicit selection all use it.
var supportedCompositions = map[string]bool{
	"backend+cli":          true,
	"backend+frontend":     true,
	"cli+monorepo-tooling": true,
	"cli+scripts":          true,
	"desktop+plugin":       true,
	"desktop+scripts":      true,
}

// SupportedComposition reports whether the distinct project types can be
// combined, regardless of their order.
func SupportedComposition(projectTypeIDs []string) bool {
	if len(projectTypeIDs) <= 1 {
		return true
	}
	ids := append([]string{}, projectTypeIDs...)
	sort.Strings(ids)
	return supportedCompositions[strings.Join(ids, "+")]
}
