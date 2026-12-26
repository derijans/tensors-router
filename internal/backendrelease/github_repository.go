package backendrelease

import (
	"errors"
	"net/url"
	"regexp"
	"strings"

	"tensors-router/internal/backendkind"
)

const gitHubHost = "github.com"

var (
	gitHubOwnerName      = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9_-]{0,99})$`)
	gitHubRepositoryName = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)

	errNotAGitHubRepository = errors.New("must have the form https://github.com/<owner>/<repository>")
)

type GitHubRepository struct {
	Owner string
	Name  string
}

func ParseGitHubRepository(address string) (GitHubRepository, error) {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil || parsed.Scheme != "https" || !strings.EqualFold(parsed.Host, gitHubHost) || parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return GitHubRepository{}, errNotAGitHubRepository
	}
	owner, name, found := strings.Cut(strings.Trim(parsed.Path, "/"), "/")
	name = strings.TrimSuffix(name, ".git")
	if !found || !gitHubOwnerName.MatchString(owner) || !gitHubRepositoryName.MatchString(name) || strings.Trim(name, ".") == "" {
		return GitHubRepository{}, errNotAGitHubRepository
	}
	return GitHubRepository{Owner: owner, Name: name}, nil
}

func (repository GitHubRepository) URL() string {
	return "https://" + gitHubHost + "/" + repository.Owner + "/" + repository.Name
}

func (repository GitHubRepository) IsOfficialFor(kind backendkind.Kind) bool {
	return strings.EqualFold(repository.URL(), kind.OfficialRepositoryURL)
}
