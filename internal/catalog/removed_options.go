package catalog

import (
	"reflect"
	"strings"

	"tensors-router/internal/backendmode"
)

type RemovedOptionEffect string

const (
	RemovedOptionRejected RemovedOptionEffect = "rejected"
	RemovedOptionIgnored  RemovedOptionEffect = "ignored"
)

type RemovedOption struct {
	Key         string
	BackendMode string
	RemovedIn   string
	Effect      RemovedOptionEffect
	Reason      string
}

const (
	sdcppDGLOnlyRelease  = "master-1116-bf31b9c"
	sdcppNoUpscaleRoute  = "master-1121-8187e47"
	sdcppDGLOnlyFeatures = "PhotoMaker, PuLID, IP-Adapter and AnimateDiff run only as DGL scripts since stable-diffusion.cpp master-1116"
)

var removedOptions = []RemovedOption{
	{Key: "sdphotomaker", BackendMode: backendmode.LlamaSDCPP, RemovedIn: sdcppDGLOnlyRelease, Effect: RemovedOptionRejected, Reason: sdcppDGLOnlyFeatures},
	{Key: "sdipadapter", BackendMode: backendmode.LlamaSDCPP, RemovedIn: sdcppDGLOnlyRelease, Effect: RemovedOptionRejected, Reason: sdcppDGLOnlyFeatures},
	{Key: "sdmotionmodule", BackendMode: backendmode.LlamaSDCPP, RemovedIn: sdcppDGLOnlyRelease, Effect: RemovedOptionRejected, Reason: sdcppDGLOnlyFeatures},
	{Key: "sdpulidweights", BackendMode: backendmode.LlamaSDCPP, RemovedIn: sdcppDGLOnlyRelease, Effect: RemovedOptionRejected, Reason: sdcppDGLOnlyFeatures},
	{Key: "sdpulididembedding", BackendMode: backendmode.LlamaSDCPP, RemovedIn: sdcppDGLOnlyRelease, Effect: RemovedOptionRejected, Reason: sdcppDGLOnlyFeatures},
	{Key: "sdpulididweight", BackendMode: backendmode.LlamaSDCPP, RemovedIn: sdcppDGLOnlyRelease, Effect: RemovedOptionRejected, Reason: sdcppDGLOnlyFeatures},
	{Key: "high_noise_sampling_method", BackendMode: backendmode.LlamaSDCPP, RemovedIn: sdcppDGLOnlyRelease, Effect: RemovedOptionIgnored, Reason: "set high_noise_sample_params.sample_method per request"},
	{Key: "sdimagepreprocess", BackendMode: backendmode.LlamaSDCPP, RemovedIn: sdcppDGLOnlyRelease, Effect: RemovedOptionIgnored, Reason: "image preprocessing rules need a DGL script"},
	{Key: "sdupscaler", BackendMode: backendmode.LlamaSDCPP, RemovedIn: sdcppNoUpscaleRoute, Effect: RemovedOptionIgnored, Reason: "sd-server no longer upscales; use sdhiresupscalersdir for hires upscalers"},
}

func RemovedOptionsFor(mode string) []RemovedOption {
	matching := make([]RemovedOption, 0)
	for _, option := range removedOptions {
		if option.BackendMode == mode {
			matching = append(matching, option)
		}
	}
	return matching
}

func RemovedOptionFor(key string, mode string) (RemovedOption, bool) {
	for _, option := range removedOptions {
		if option.Key == key && option.BackendMode == mode {
			return option, true
		}
	}
	return RemovedOption{}, false
}

func (option RemovedOption) IsSetIn(config RuntimeConfig) bool {
	index, ok := runtimeConfigFieldIndex(option.Key)
	if !ok {
		return false
	}
	return runtimeValueIsSet(reflect.ValueOf(config).Field(index))
}

func runtimeConfigFieldIndex(key string) (int, bool) {
	configType := reflect.TypeFor[RuntimeConfig]()
	for index := range configType.NumField() {
		name, _, _ := strings.Cut(configType.Field(index).Tag.Get("json"), ",")
		if name == key {
			return index, true
		}
	}
	return 0, false
}

func runtimeValueIsSet(value reflect.Value) bool {
	if value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return false
		}
		value = value.Elem()
	}
	switch value.Kind() {
	case reflect.String:
		return strings.TrimSpace(value.String()) != ""
	case reflect.Slice, reflect.Map:
		return value.Len() > 0
	default:
		return !value.IsZero()
	}
}
