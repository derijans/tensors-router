package vllm

const (
	InstallProofServing = "serving"
	InstallProofImport  = "import"
)

func installProofFor(installMethod string) string {
	if installMethod == installMethodPackages {
		return InstallProofImport
	}
	return InstallProofServing
}
