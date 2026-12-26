package backendsettings

import (
	"fmt"
	"net/url"
	"slices"
	"strings"

	"tensors-router/internal/config"
)

const koboldAdminPasswordFlag = "--adminpassword"

var secretFlags = []string{"--api-key", "--hf-token", "-hft"}

func rejectSecretArguments(effective config.Config) error {
	for _, field := range fields {
		if field.Kind != KindStringList {
			continue
		}
		entries, err := decodeStringList(field.read(effective))
		if err != nil {
			return fmt.Errorf("%s: %w", field.Key, err)
		}
		for _, argument := range entries {
			if err := rejectSecretArgument(field.Key, argument); err != nil {
				return err
			}
		}
	}
	return nil
}

func rejectSecretArgument(key string, argument string) error {
	name, value, _ := strings.Cut(strings.TrimSpace(argument), "=")
	flag := strings.ReplaceAll(name, "_", "-")
	if slices.Contains(secretFlags, flag) || abbreviatesKoboldAdminPassword(flag) {
		return fmt.Errorf("%s contains %s, and secrets are not stored in the router database because it can be downloaded; pass the secret in a file or an environment variable", key, flag)
	}
	if containsURLCredentials(argument) || containsURLCredentials(value) {
		return fmt.Errorf("%s contains a link with a user name or password, and secrets are not stored in the router database because it can be downloaded", key)
	}
	return nil
}

func abbreviatesKoboldAdminPassword(flag string) bool {
	return len(flag) > len("--admin") && strings.HasPrefix(koboldAdminPasswordFlag, flag)
}

func containsURLCredentials(value string) bool {
	parsed, err := url.Parse(value)
	return err == nil && parsed.Host != "" && parsed.User != nil
}
