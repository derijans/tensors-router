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

type GitHubReleaseFile struct {
	Repository GitHubRepository
	Tag        string
	FileName   string
}

func ParseGitHubReleaseFile(link string) (GitHubReleaseFile, bool) {
	parsed, err := url.Parse(link)
	if err != nil {
		return GitHubReleaseFile{}, false
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) != 6 || parts[2] != "releases" || parts[3] != "download" {
		return GitHubReleaseFile{}, false
	}
	parsed.Path, parsed.RawPath = strings.Join(parts[:2], "/"), ""
	repository, err := ParseGitHubRepository(parsed.String())
	return GitHubReleaseFile{Repository: repository, Tag: parts[4], FileName: parts[5]}, err == nil
}
