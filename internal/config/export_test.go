package config

import (
	"maps"
	"slices"
)

func SectionKeys(section string) []string {
	cfg := Defaults()
	return slices.Sorted(maps.Keys(cfg.schema()[section].Fields))
}
