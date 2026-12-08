package native

import (
	"testing"

	"tensors-router/internal/catalog"
)

func TestSDCPPAlwaysDisablesMediaView(t *testing.T) {
	args := sdcppRuntimeArguments(t, catalog.RuntimeConfig{SDModel: "C:/models/dream.safetensors"})
	if !containsArgument(args, "--no-media-view") {
		t.Fatalf("sd-server must run with --no-media-view so /sdcpp/v1/view cannot serve router files: %#v", args)
	}
}
