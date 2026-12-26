package backendinventory

import (
	"strings"
	"testing"
)

func TestSourceLinksThatCouldCarrySecretsAreRefused(t *testing.T) {
	provenance := Provenance{Origin: OriginLink, Trust: TrustOperatorChecksum}
	for _, link := range []string{
		"https://user:secret@example.com/llama.zip", "https://token@example.com/llama.zip", "https://example.com/llama.zip?token=secret",
		"https://example.com/llama.zip?", "https://example.com/llama.zip#secret", "http://example.com/llama.zip", "file:///llama.zip",
	} {
		provenance.SourceURL = link
		if _, err := provenance.Cleaned(); err == nil {
			t.Errorf("%s was accepted", link)
		} else if strings.Contains(err.Error(), "secret@") || strings.Contains(err.Error(), "token=") {
			t.Errorf("the refusal repeats the secret: %v", err)
		}
	}
	provenance.SourceURL = "https://example.com/builds/llama.zip"
	if _, err := provenance.Cleaned(); err != nil {
		t.Fatal(err)
	}
}

func TestAnUploadCannotClaimToBeSigned(t *testing.T) {
	if _, err := (Provenance{Origin: OriginUploaded, Trust: TrustSigned}).Cleaned(); err == nil {
		t.Fatal("an uploaded backend was recorded as signed")
	}
	if _, err := (Provenance{Trust: TrustUploaded}).Cleaned(); err == nil {
		t.Fatal("a backend without an origin was accepted")
	}
}

func TestALongFileNameKeepsItsEnding(t *testing.T) {
	cleaned := CleanFileName(" b1\n" + strings.Repeat("v", 300) + "-cuda.tar.gz ")
	if !strings.HasPrefix(cleaned, "b1vvv") || !strings.HasSuffix(cleaned, "v-cuda.tar.gz") || len(cleaned) != maximumFileNameLength {
		t.Fatalf("name = %q with %d characters", cleaned, len(cleaned))
	}
}

func TestShownTextLosesControlCharactersAndLength(t *testing.T) {
	cleaned, err := Provenance{Origin: OriginUploaded, Trust: TrustUploaded, Version: " b1\x1b[31m\u202egnp.exe\n" + strings.Repeat("v", 300)}.Cleaned()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(cleaned.Version, "b1[31mgnp.exev") || len(cleaned.Version) != maximumVersionLength {
		t.Fatalf("version = %q", cleaned.Version)
	}
}
