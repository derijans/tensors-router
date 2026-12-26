package backendarchive

import (
	"path"
	"strings"
)

type ExecutableSearch struct {
	MatchesFileName func(fileName string) bool
	IsPreferredPath func(archivePath string) bool
}

func (archive *Archive) FindExecutable(search ExecutableSearch) (string, bool) {
	best := executableCandidate{}
	for _, name := range archive.files {
		if !search.MatchesFileName(path.Base(name)) {
			continue
		}
		candidate := executableCandidate{path: name, preferred: search.IsPreferredPath(name), depth: strings.Count(name, "/")}
		if best.path == "" || candidate.beats(best) {
			best = candidate
		}
	}
	return best.path, best.path != ""
}

type executableCandidate struct {
	path      string
	preferred bool
	depth     int
}

func (candidate executableCandidate) beats(other executableCandidate) bool {
	if candidate.preferred != other.preferred {
		return candidate.preferred
	}
	if candidate.depth != other.depth {
		return candidate.depth < other.depth
	}
	return candidate.path < other.path
}
