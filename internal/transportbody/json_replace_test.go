package transportbody

import "testing"

var replaceJobID = JSONRewrite{Replacements: map[string]StringReplacement{"id": {From: "job_koboldcpp", To: "kcpp-alias"}}}

func TestReplacementsRewriteNonSelectorRootKey(t *testing.T) {
	input := `{"id":"job_koboldcpp","kind":"img_gen","created":17}`
	want := map[string]any{"id": "kcpp-alias", "kind": "img_gen", "created": 17.0}
	assertRewrittenRoot(t, input, replaceJobID, want)
}

func TestReplacementsKeepNestedKeyOfTheSameName(t *testing.T) {
	input := `{"result":{"id":"job_koboldcpp"},"items":[{"id":"job_koboldcpp"}],"id":"job_koboldcpp"}`
	want := map[string]any{
		"result": map[string]any{"id": "job_koboldcpp"},
		"items":  []any{map[string]any{"id": "job_koboldcpp"}},
		"id":     "kcpp-alias",
	}
	assertRewrittenRoot(t, input, replaceJobID, want)
}

func TestReplacementsKeepNonSelectorRootKeyWithOtherValue(t *testing.T) {
	assertRewrittenRoot(t, `{"id":"job_other"}`, replaceJobID, map[string]any{"id": "job_other"})
}

func TestReplacementsPassNonStringNonSelectorValueThrough(t *testing.T) {
	assertRewrittenRoot(t, `{"id":42,"kind":"img_gen"}`, replaceJobID, map[string]any{"id": 42.0, "kind": "img_gen"})
}

func TestReplacementsStillRejectNonStringSelector(t *testing.T) {
	rewrite := JSONRewrite{Replacements: map[string]StringReplacement{PathModel: {To: "local"}}}
	if _, err := RewriteJSON([]byte(`{"model":5}`), rewrite); err == nil {
		t.Fatal("a non-string model selector was accepted")
	}
}
