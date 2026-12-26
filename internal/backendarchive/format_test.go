package backendarchive

import "testing"

func TestTheEndingOfAFileNameDecidesTheFormat(t *testing.T) {
	for name, want := range map[string]Format{
		"llama.zip": FormatZip, "LLAMA.ZIP": FormatZip, "my #2 build?.zip": FormatZip, "100%.tar.gz": FormatTarGz, "a.tgz": FormatTarGz,
		"llama-server": FormatNone, "llama.zip.exe": FormatNone, "notes?a.zip#x": FormatNone,
	} {
		if got := DetectFormat(name); got != want {
			t.Errorf("format of the file %q = %q, want %q", name, got, want)
		}
	}
	for address, want := range map[string]Format{
		"https://example.test/a.zip?token=x": FormatZip, "https://example.test/a.tar.gz#part": FormatTarGz, "https://example.test/a?name=b.zip": FormatNone,
	} {
		if got := DetectFormatOfURL(address); got != want {
			t.Errorf("format of the address %q = %q, want %q", address, got, want)
		}
	}
}
