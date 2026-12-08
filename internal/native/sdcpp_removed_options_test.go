package native

import (
	"strings"
	"testing"

	"tensors-router/internal/catalog"
)

func TestSDCPPRefusesLaunchWithOptionsOnlyDGLScriptsSupport(t *testing.T) {
	for key, raw := range map[string]string{
		"sdphotomaker":       `{"sdmodel":"C:/models/dream.safetensors","sdphotomaker":"C:/models/photomaker.safetensors"}`,
		"sdipadapter":        `{"sdmodel":"C:/models/dream.safetensors","sdipadapter":"C:/models/ip-adapter.safetensors"}`,
		"sdmotionmodule":     `{"sdmodel":"C:/models/dream.safetensors","sdmotionmodule":"C:/models/motion.safetensors"}`,
		"sdpulidweights":     `{"sdmodel":"C:/models/dream.safetensors","sdpulidweights":"C:/models/pulid.safetensors"}`,
		"sdpulididembedding": `{"sdmodel":"C:/models/dream.safetensors","sdpulididembedding":"C:/models/pulid.bin"}`,
		"sdpulididweight":    `{"sdmodel":"C:/models/dream.safetensors","sdpulididweight":0.75}`,
	} {
		t.Run(key, func(t *testing.T) {
			_, err := sdcppArguments(decodeScenario(t, raw), sdcppTestLaunchTarget())
			if err == nil {
				t.Fatalf("launch with %s succeeded, but sd-server master-1116 removed it", key)
			}
			if !strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), "master-1116") {
				t.Fatalf("launch error %q does not name %s and master-1116", err, key)
			}
		})
	}
}

func TestSDCPPLaunchDropsIgnoredRemovedOptions(t *testing.T) {
	for key, testCase := range map[string]struct {
		raw  string
		flag string
	}{
		"high_noise_sampling_method": {`{"sdmodel":"C:/models/dream.safetensors","high_noise_sampling_method":"euler_a"}`, "--high-noise-sampling-method"},
		"sdimagepreprocess":          {`{"sdmodel":"C:/models/dream.safetensors","sdimagepreprocess":["target=ref,mode=none"]}`, "--image-preprocess"},
		"sdupscaler":                 {`{"sdmodel":"C:/models/dream.safetensors","sdupscaler":"C:/models/upscale.pth"}`, "--upscale-model"},
	} {
		t.Run(key, func(t *testing.T) {
			args, err := sdcppArguments(decodeScenario(t, testCase.raw), sdcppTestLaunchTarget())
			if err != nil {
				t.Fatalf("launch with ignored %s failed: %v", key, err)
			}
			if containsArgument(args, testCase.flag) {
				t.Fatalf("launch still sends %s for %s: %#v", testCase.flag, key, args)
			}
		})
	}
}

func TestSDCPPLaunchWithoutRemovedOptionsSucceeds(t *testing.T) {
	if _, err := sdcppArguments(catalog.RuntimeConfig{SDModel: "C:/models/dream.safetensors"}, sdcppTestLaunchTarget()); err != nil {
		t.Fatalf("minimal launch failed: %v", err)
	}
}

func sdcppTestLaunchTarget() launchTarget {
	return launchTarget{modelID: "model", host: loopbackHost, port: "7860"}
}
