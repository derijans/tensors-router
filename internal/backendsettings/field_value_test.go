package backendsettings

import (
	"strings"
	"testing"
)

func shownValue(t *testing.T, manager *Manager, key string) FieldValue {
	t.Helper()
	for _, shown := range manager.FieldValues() {
		if shown.Key == key {
			return shown
		}
	}
	t.Fatalf("%s is not shown", key)
	return FieldValue{}
}

func TestSecretsOfTheConfigFileAreNotShown(t *testing.T) {
	const secret = "very-secret"
	tests := map[string]struct{ arguments, shown []string }{
		"flag and value":      {[]string{"--api-key", secret, "--threads", "4"}, []string{"--api-key", "(hidden)", "--threads", "4"}},
		"flag with equals":    {[]string{"--hf_token=" + secret, "-ngl", "9"}, []string{"--hf_token=(hidden)", "-ngl", "9"}},
		"short flag":          {[]string{"-hft", secret}, []string{"-hft", "(hidden)"}},
		"abbreviated flag":    {[]string{"--adminpass", secret}, []string{"--adminpass", "(hidden)"}},
		"secret like a flag":  {[]string{"--api-key", "-" + secret}, []string{"--api-key", "(hidden)"}},
		"link":                {[]string{"--rpc", "http://user:" + secret + "@host/"}, []string{"--rpc", "(hidden)"}},
		"link behind a flag":  {[]string{"--rpc=http://user:" + secret + "@host/"}, []string{"--rpc=(hidden)"}},
		"last flag, no value": {[]string{"--threads", "4", "--api-key"}, []string{"--threads", "4", "--api-key"}},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			file := fileConfig(t)
			file.Llama.ExtraArgs = test.arguments
			shown := shownValue(t, openManager(t, newTestStore(t), file), "llama.extra_args")
			want := encodeStringList(test.shown)
			if shown.Value != want || shown.FileValue != want {
				t.Fatalf("shown = %q and %q, want %q", shown.Value, shown.FileValue, want)
			}
		})
	}
}

func TestShownValuesNameTheConfigFileValueThatDiffers(t *testing.T) {
	file := fileConfig(t)
	file.Kobold.Multiuser = 3
	manager := enabledManager(t, newTestStore(t), file)
	if _, err := manager.Change(t.Context(), Values{"kobold.multiuser": "7"}); err != nil {
		t.Fatal(err)
	}
	if shown := shownValue(t, manager, "kobold.multiuser"); shown.Value != "7" || shown.FileValue != "3" {
		t.Fatalf("shown = %+v", shown)
	}
}

func TestUndoingAChangeKeepsWhatChangedAgainMeanwhile(t *testing.T) {
	manager := enabledManager(t, newTestStore(t), fileConfig(t))
	before := manager.Effective()
	change, err := manager.ChangeReversibly(t.Context(), Values{
		"kobold.multiuser": "7", "kobold.extra_args": `["--foreground"]`, "llama.extra_args": `["--threads","4"]`, "kobold.data_dir": "./elsewhere",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Change(t.Context(), Values{"kobold.extra_args": `["--debugmode"]`}); err != nil {
		t.Fatal(err)
	}
	if err := change.UndoFor(t.Context(), "koboldcpp"); err != nil {
		t.Fatal(err)
	}
	after := manager.Effective()
	if after.Kobold.Multiuser != before.Kobold.Multiuser {
		t.Errorf("kobold.multiuser = %d was not undone", after.Kobold.Multiuser)
	}
	if strings.Join(after.Kobold.ExtraArgs, " ") != "--debugmode" {
		t.Errorf("a later change was overwritten: %v", after.Kobold.ExtraArgs)
	}
	if strings.Join(after.Llama.ExtraArgs, " ") != "--threads 4" || after.Kobold.DataDir != "./elsewhere" {
		t.Errorf("values that did not belong to the restart were undone: %v, %s", after.Llama.ExtraArgs, after.Kobold.DataDir)
	}
}
