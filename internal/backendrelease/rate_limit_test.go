package backendrelease

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fakeGitHub struct {
	source   *GitHubReleases
	requests atomic.Int32
	now      time.Time
	answer   http.HandlerFunc
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	t.Helper()
	github := &fakeGitHub{now: time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)}
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		github.requests.Add(1)
		writer.Header().Set("Date", github.now.Format(http.TimeFormat))
		github.answer(writer, request)
	}))
	t.Cleanup(server.Close)
	github.source = NewGitHubReleases(server.Client())
	github.source.apiBase = server.URL
	github.source.gate.now = func() time.Time { return github.now }
	return github
}

func (github *fakeGitHub) expectRefusalUntil(t *testing.T, until time.Time, requests int32) {
	t.Helper()
	_, err := github.source.List(t.Context(), testRepositoryURL, "")
	var limited *RateLimitError
	if !errors.As(err, &limited) || !limited.Until.Equal(until) || github.requests.Load() != requests {
		t.Fatalf("got %v after %d requests, want a pause until %s after %d", err, github.requests.Load(), until, requests)
	}
}

func refuseWith(status int, headers map[string]string) http.HandlerFunc {
	return func(writer http.ResponseWriter, _ *http.Request) {
		for name, value := range headers {
			writer.Header().Set(name, value)
		}
		writer.WriteHeader(status)
	}
}

func listNothing(writer http.ResponseWriter, _ *http.Request) {
	_, _ = writer.Write([]byte("[]"))
}

func TestNoRequestIsSentUntilTheRateLimitEnds(t *testing.T) {
	github := newFakeGitHub(t)
	reset := github.now.Add(37 * time.Minute)
	for name, answer := range map[string]http.HandlerFunc{
		"reset time":  refuseWith(http.StatusForbidden, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": strconv.FormatInt(reset.Unix(), 10)}),
		"retry after": refuseWith(http.StatusTooManyRequests, map[string]string{"Retry-After": strconv.Itoa(37 * 60)}),
	} {
		t.Run(name, func(t *testing.T) {
			github := newFakeGitHub(t)
			github.answer = answer
			github.expectRefusalUntil(t, reset, 1)
			github.now = github.now.Add(36 * time.Minute)
			github.expectRefusalUntil(t, reset, 1)
			github.now, github.answer = reset, listNothing
			if _, err := github.source.List(t.Context(), testRepositoryURL, ""); err != nil || github.requests.Load() != 2 {
				t.Fatalf("after the reset: %v, %d requests", err, github.requests.Load())
			}
		})
	}
}

func TestTheLastAllowedRequestStopsTheNextOne(t *testing.T) {
	github := newFakeGitHub(t)
	reset := github.now.Add(10 * time.Minute)
	github.answer = func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("X-RateLimit-Remaining", "0")
		writer.Header().Set("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
		listNothing(writer, request)
	}
	if _, err := github.source.List(t.Context(), testRepositoryURL, ""); err != nil {
		t.Fatal(err)
	}
	github.expectRefusalUntil(t, reset, 1)
}

func TestAWrongClockDoesNotChangeTheLengthOfThePause(t *testing.T) {
	github := newFakeGitHub(t)
	serverNow := github.now
	github.source.gate.now = func() time.Time { return serverNow.Add(-5 * time.Hour) }
	github.answer = refuseWith(http.StatusForbidden, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": strconv.FormatInt(serverNow.Add(20*time.Minute).Unix(), 10)})
	github.expectRefusalUntil(t, serverNow.Add(-5*time.Hour+20*time.Minute), 1)
}

func TestUnexplainedRefusalsPauseLongerEachTime(t *testing.T) {
	github := newFakeGitHub(t)
	github.answer = refuseWith(http.StatusForbidden, nil)
	for attempt, pause := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute} {
		until := github.now.Add(pause)
		github.expectRefusalUntil(t, until, int32(attempt+1))
		github.now = until
	}
}

func TestReleaseRequestsAreSmallSerialAndConditional(t *testing.T) {
	github := newFakeGitHub(t)
	var active, overlapping atomic.Int32
	github.answer = func(writer http.ResponseWriter, request *http.Request) {
		if active.Add(1) > 1 {
			overlapping.Add(1)
		}
		defer active.Add(-1)
		time.Sleep(20 * time.Millisecond)
		if request.URL.Query().Get("per_page") != "30" || request.Header.Get("Authorization") != "" {
			t.Errorf("unexpected request %s", request.URL)
		}
		if request.Header.Get("If-None-Match") == `W/"known"` {
			writer.WriteHeader(http.StatusNotModified)
			return
		}
		writer.Header().Set("ETag", `W/"known"`)
		listNothing(writer, request)
	}
	results := make(chan error, 4)
	for range cap(results) {
		go func() {
			_, err := github.source.List(t.Context(), testRepositoryURL, "")
			results <- err
		}()
	}
	for range cap(results) {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	if overlapping.Load() != 0 {
		t.Fatalf("%d requests ran at the same time as another", overlapping.Load())
	}
	listing, err := github.source.List(t.Context(), testRepositoryURL, `W/"known"`)
	if err != nil || !listing.NotModified || listing.ETag != `W/"known"` {
		t.Fatalf("listing = %+v (%v)", listing, err)
	}
}

func TestAnEndlessReleaseListIsRefused(t *testing.T) {
	github := newFakeGitHub(t)
	github.answer = func(writer http.ResponseWriter, _ *http.Request) {
		block := []byte(strings.Repeat(" ", 1<<20))
		for range maximumReleaseResponseBytes>>20 + 1 {
			_, _ = writer.Write(block)
		}
	}
	if _, err := github.source.List(t.Context(), testRepositoryURL, ""); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("got %v", err)
	}
}

func TestASingleReleaseIsReadByItsID(t *testing.T) {
	github := newFakeGitHub(t)
	digest := strings.Repeat("a", 64)
	github.answer = func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/repos/owner/repository/releases/77" {
			http.NotFound(writer, request)
			return
		}
		_, _ = fmt.Fprintf(writer, `{"id":77,"tag_name":"b1","assets":[
			{"name":"ready.zip","state":"uploaded","size":5,"digest":"sha256:%s"},
			{"name":"md5.zip","state":"uploaded","size":5,"digest":"md5:%s"},
			{"name":"unfinished.zip","state":"starter"}]}`, digest, digest)
	}
	release, err := github.source.Release(t.Context(), testRepositoryURL, "77")
	if err != nil {
		t.Fatal(err)
	}
	if len(release.Assets) != 2 || release.Assets[0].SHA256 != digest || release.Assets[1].SHA256 != "" {
		t.Fatalf("assets = %+v", release.Assets)
	}
	for _, id := range []string{"78", "../77", ""} {
		if _, err := github.source.Release(t.Context(), testRepositoryURL, id); !errors.Is(err, ErrReleaseGone) {
			t.Errorf("release %q = %v", id, err)
		}
	}
}

func TestOnlyPlainGitHubRepositoryAddressesAreAccepted(t *testing.T) {
	for address, want := range map[string]string{
		"https://github.com/owner/repository":            testRepositoryURL,
		" https://GitHub.com/owner/repository.git/ ":     testRepositoryURL,
		"http://github.com/owner/repository":             "",
		"https://github.com.example.com/owner/name":      "",
		"https://user:secret@github.com/owner/name":      "",
		"https://github.com/owner":                       "",
		"https://github.com/owner/name/releases":         "",
		"https://github.com/owner/..":                    "",
		"https://github.com/owner/name?token=x":          "",
		"https://github.com/owner/name%2F..%2F..%2Fuser": "",
	} {
		repository, err := ParseGitHubRepository(address)
		if (err == nil) != (want != "") || err == nil && repository.URL() != want {
			t.Errorf("%s = %s (%v), want %q", address, repository.URL(), err, want)
		}
	}
}
