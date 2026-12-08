package transportbody

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

var dropModel = JSONRewrite{DropRootFields: map[string]bool{PathModel: true}}

func TestDropRootFieldsRemovesModelAnywhereInRoot(t *testing.T) {
	for name, testCase := range map[string]struct {
		input string
		want  map[string]any
	}{
		"first":            {`{"model":"public","prompt":"cat","steps":4}`, map[string]any{"prompt": "cat", "steps": 4.0}},
		"middle":           {`{"prompt":"cat","model":"public","steps":4}`, map[string]any{"prompt": "cat", "steps": 4.0}},
		"last":             {`{"prompt":"cat","steps":4,"model":"public"}`, map[string]any{"prompt": "cat", "steps": 4.0}},
		"only":             {`{"model":"public"}`, map[string]any{}},
		"object value":     {`{"prompt":"cat","model":{"recipe":"nucleus","models":{"dit":"a.gguf"}},"steps":4}`, map[string]any{"prompt": "cat", "steps": 4.0}},
		"number value":     {`{"model":5,"prompt":"cat"}`, map[string]any{"prompt": "cat"}},
		"duplicated":       {`{"model":"a","prompt":"cat","model":"b"}`, map[string]any{"prompt": "cat"}},
		"spaced":           {` { "prompt" : "cat" , "model" : [ 1 , 2 ] , "steps" : 4 } `, map[string]any{"prompt": "cat", "steps": 4.0}},
		"escaped key name": {`{"model":"public","prompt":"cat"}`, map[string]any{"prompt": "cat"}},
	} {
		t.Run(name, func(t *testing.T) {
			assertRewrittenRoot(t, testCase.input, dropModel, testCase.want)
		})
	}
}

func TestDropRootFieldsKeepsNestedModel(t *testing.T) {
	input := `{"model":"public","extra":{"model":"nested"},"items":[{"model":"in-array"}]}`
	want := map[string]any{"extra": map[string]any{"model": "nested"}, "items": []any{map[string]any{"model": "in-array"}}}
	assertRewrittenRoot(t, input, dropModel, want)
}

func TestDropRootFieldsBeatsModelInsertion(t *testing.T) {
	rewrite := JSONRewrite{DropRootFields: map[string]bool{PathModel: true}, Insertions: map[string]string{PathModel: "local"}}
	assertRewrittenRoot(t, `{"prompt":"cat"}`, rewrite, map[string]any{"prompt": "cat"})
	assertRewrittenRoot(t, `{"model":"public","prompt":"cat"}`, rewrite, map[string]any{"prompt": "cat"})
}

func TestDropRootFieldsKeepsOtherRewrites(t *testing.T) {
	rewrite := JSONRewrite{
		DropRootFields: map[string]bool{PathModel: true},
		Replacements:   map[string]StringReplacement{PathImageModel: {To: "local-image"}},
	}
	input := `{"model":{"recipe":"x"},"sd_model_checkpoint":"public-image","prompt":"cat"}`
	assertRewrittenRoot(t, input, rewrite, map[string]any{"sd_model_checkpoint": "local-image", "prompt": "cat"})
}

func TestDropRootFieldsStillRejectsInvalidDroppedValue(t *testing.T) {
	if _, err := RewriteJSON([]byte(`{"model":{"recipe":},"prompt":"cat"}`), dropModel); err == nil {
		t.Fatal("invalid JSON inside a dropped field was accepted")
	}
}

func TestDropRootFieldsPassesLongKeysThrough(t *testing.T) {
	longKey := strings.Repeat("k", 4*selectorValueLimit)
	input := `{"model":"public","` + longKey + `":"value","prompt":"cat"}`
	assertRewrittenRoot(t, input, dropModel, map[string]any{longKey: "value", "prompt": "cat"})
}

func assertRewrittenRoot(t *testing.T, input string, rewrite JSONRewrite, want map[string]any) {
	t.Helper()
	output, err := RewriteJSON([]byte(input), rewrite)
	if err != nil {
		t.Fatalf("rewrite %q failed: %v", input, err)
	}
	var got map[string]any
	if err := json.Unmarshal(output, &got); err != nil {
		t.Fatalf("rewrite of %q produced invalid JSON %q: %v", input, output, err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("rewrite of %q = %s, want %#v", input, output, want)
	}
}
