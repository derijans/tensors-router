package vllmconversion

import (
	"encoding/json"
	"reflect"
	"strings"
)

const (
	noteDefaultValue = "The usual value, so nothing is lost."
	noteUnusedOption = "Without effect in the old config, because %s is not set."
)

var usualValues = map[string][]string{
	"chatcompletionsadapter": {`"AutoGuess"`},
	"ropeconfig":             {`[0,10000]`},
	"moeexperts":             {`-1`},
	"maingpu":                {`-1`},
	"splitmode":              {`"layer"`},
	"quantkv":                {`"f16"`},
	"cache_type_k":           {`"f16"`},
	"cache_type_v":           {`"f16"`},
	"maxrequestsize":         {`32`},
	"defaultgenamt":          {`1024`},
}

var neededFieldByOption = map[string]string{
	"loramult":         "lora",
	"draftamount":      "draftmodel",
	"draftgpulayers":   "draftmodel",
	"draftgpusplit":    "draftmodel",
	"mmprojcpu":        "mmproj",
	"mmproj_device":    "mmproj",
	"visionmaxres":     "mmproj",
	"visionmintokens":  "mmproj",
	"visionmaxtokens":  "mmproj",
	"embeddingsmaxctx": "embeddingsmodel",
	"embeddingsgpu":    "embeddingsmodel",
	"ttsgpu":           "ttsmodel",
	"ttsmaxlen":        "ttsmodel",
	"ttsthreads":       "ttsmodel",
	"admindir":         "admin",
}

func (source Source) hasUsualValue(field string) bool {
	var value any
	if json.Unmarshal(source.values[field], &value) != nil {
		return false
	}
	for _, usual := range usualValues[field] {
		var expected any
		if json.Unmarshal([]byte(usual), &expected) == nil && reflect.DeepEqual(value, expected) {
			return true
		}
	}
	return false
}

func (source Source) missingFieldFor(option string) (string, bool) {
	needed, dependent := neededFieldByOption[option]
	if !dependent && strings.HasPrefix(option, "sd") {
		needed, dependent = "sdmodel", option != "sdmodel"
	}
	return needed, dependent && isEmptyValue(source.values[needed])
}
