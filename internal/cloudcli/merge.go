package cloudcli

import (
	"slices"
	"strings"

	"github.com/pmezard/go-difflib/difflib"
)

// An absent file differs from a present, empty file.
type fileVersion struct {
	text   string
	exists bool
}

func version(files map[string]string, name string) fileVersion {
	text, ok := files[name]
	return fileVersion{text, ok}
}

func mergeFile(base, local, remote fileVersion) (fileVersion, bool) {
	switch {
	case local == remote || remote == base:
		return local, true
	case local == base:
		return remote, true
	case !base.exists || !local.exists || !remote.exists:
		return local, false
	}
	merged, ok := mergeLines(base.text, local.text, remote.text)
	if !ok {
		return local, false
	}
	return fileVersion{merged, true}, true
}

type edit struct {
	start, end int
	text       string
}

func lineEdits(base, changed []string) []edit {
	var edits []edit
	for _, op := range difflib.NewMatcher(base, changed).GetOpCodes() {
		if op.Tag != 'e' {
			edits = append(edits, edit{op.I1, op.I2, strings.Join(changed[op.J1:op.J2], "")})
		}
	}
	return edits
}

// Combine edits in base-line coordinates. If edits overlap, leave the complete
// local file available for manual resolution, including its original formatting.
func mergeLines(base, local, remote string) (string, bool) {
	baseCount := int64(strings.Count(base, "\n") + 1)
	otherCount := int64(strings.Count(local, "\n") + strings.Count(remote, "\n") + 2)
	// Bound sequence matching on large/repetitive inputs; both originals are
	// still available for manual resolution.
	if baseCount*otherCount > 32_000_000 || otherCount > 100_000 {
		return "", false
	}
	lines := strings.SplitAfter(base, "\n")
	edits := append(lineEdits(lines, strings.SplitAfter(local, "\n")), lineEdits(lines, strings.SplitAfter(remote, "\n"))...)
	slices.SortFunc(edits, func(a, b edit) int {
		if a.start != b.start {
			return a.start - b.start
		}
		return a.end - b.end // an insertion at a boundary precedes the replacement
	})
	edits = slices.Compact(edits)
	var out strings.Builder
	next := 0
	for i, e := range edits {
		if e.start < next || (i > 0 && e.start == e.end && edits[i-1].start == e.start) {
			return "", false
		}
		for _, line := range lines[next:e.start] {
			out.WriteString(line)
		}
		out.WriteString(e.text)
		next = e.end
	}
	for _, line := range lines[next:] {
		out.WriteString(line)
	}
	return out.String(), true
}
