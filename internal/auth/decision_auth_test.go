package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDecisionRoutesRequireInferenceCredentials(t *testing.T) {
	policy, err := NewPolicy(PolicyConfig{
		AllowedCIDRs:  []string{"127.0.0.0/8"},
		Profile:       ProfileSecure,
		InferenceKeys: []string{"inference"},
		AdminKeys:     []string{"admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/v1/systemone", "/v1/decisions"} {
		for token, want := range map[string]int{"": http.StatusUnauthorized, "admin": http.StatusUnauthorized, "inference": http.StatusNoContent} {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, path, nil)
			request.RemoteAddr = "127.0.0.1:1234"
			if token != "" {
				request.Header.Set("Authorization", "Bearer "+token)
			}
			policy.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})).ServeHTTP(recorder, request)
			if recorder.Code != want {
				t.Fatalf("path %s token %q: got %d want %d", path, token, recorder.Code, want)
			}
		}
	}
}
