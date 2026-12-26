package update

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"tensors-router/internal/backendarchive"
)

func installReleasePayloads(ctx context.Context, payloadPaths []string, target downloadTarget) (string, *installationPromotion, error) {
	if len(payloadPaths) == 0 {
		return "", nil, fmt.Errorf("%s release has no payloads", target.Name)
	}
	if len(payloadPaths) == 1 {
		return installDownloadedPayload(ctx, payloadPaths[0], target)
	}
	format := backendarchive.DetectFormat(payloadPaths[0])
	if format == backendarchive.FormatNone {
		return "", nil, fmt.Errorf("%s primary payload must be an archive when companion payloads are present", target.Name)
	}
	return installArchive(ctx, payloadPaths[0], format, payloadPaths[1:], target)
}

func installDownloadedPayload(ctx context.Context, payloadPath string, target downloadTarget) (string, *installationPromotion, error) {
	format := backendarchive.DetectFormatOfURL(target.URL)
	if format == backendarchive.FormatNone {
		format = backendarchive.DetectFormat(payloadPath)
	}
	if format == backendarchive.FormatNone {
		return installExecutablePayload(payloadPath, target)
	}
	return installArchive(ctx, payloadPath, format, nil, target)
}

func installExecutablePayload(payloadPath string, target downloadTarget) (string, *installationPromotion, error) {
	if err := os.Chmod(payloadPath, 0o755); err != nil {
		return "", nil, err
	}
	promotion, err := promoteBinary(payloadPath, target.BinaryPath)
	if err != nil {
		return "", nil, err
	}
	binarySHA256, err := fileSHA256Hex(target.BinaryPath)
	if err != nil {
		_ = promotion.Rollback()
		return "", nil, err
	}
	return binarySHA256, promotion, nil
}

func installArchive(ctx context.Context, archivePath string, format backendarchive.Format, companionPaths []string, target downloadTarget) (string, *installationPromotion, error) {
	archive, err := backendarchive.Inspect(ctx, archivePath, format, backendarchive.DefaultLimits())
	if err != nil {
		return "", nil, err
	}
	layout, err := planInstallLayout(archive, target)
	if err != nil {
		return "", nil, err
	}
	stagingDir := layout.installDir + ".staged"
	if err := removeInstallDir(stagingDir); err != nil {
		return "", nil, err
	}
	if err := os.MkdirAll(stagingDir, 0o755); err != nil {
		return "", nil, err
	}
	defer os.RemoveAll(stagingDir)
	if err := extractInto(ctx, stagingDir, archive, layout.stripTopLevelDirectory); err != nil {
		return "", nil, err
	}
	stagedBinaryPath := filepath.Join(stagingDir, filepath.FromSlash(layout.binaryPath))
	for _, companionPath := range companionPaths {
		if err := extractCompanion(ctx, companionPath, filepath.Dir(stagedBinaryPath), target); err != nil {
			return "", nil, err
		}
	}
	return promoteStagedInstallation(stagingDir, stagedBinaryPath, layout)
}

func extractCompanion(ctx context.Context, companionPath string, binaryDir string, target downloadTarget) error {
	format := backendarchive.DetectFormat(companionPath)
	if format == backendarchive.FormatNone {
		return fmt.Errorf("%s companion payload must be an archive", target.Name)
	}
	companion, err := backendarchive.Inspect(ctx, companionPath, format, backendarchive.DefaultLimits())
	if err != nil {
		return err
	}
	_, isWrapped := companion.TopLevelDirectory()
	return extractInto(ctx, binaryDir, companion, isWrapped)
}

func extractInto(ctx context.Context, directory string, archive *backendarchive.Archive, stripTopLevelDirectory bool) error {
	destination, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	defer destination.Close()
	return archive.Extract(ctx, backendarchive.Extraction{Destination: destination, StripTopLevelDirectory: stripTopLevelDirectory})
}

func promoteStagedInstallation(stagingDir string, stagedBinaryPath string, layout installLayout) (string, *installationPromotion, error) {
	binarySHA256, err := fileSHA256Hex(stagedBinaryPath)
	if err != nil {
		return "", nil, err
	}
	if err := os.Chmod(stagedBinaryPath, 0o755); err != nil {
		return "", nil, err
	}
	promotion, err := promoteArchiveTree(stagingDir, layout.installDir, layout.binaryPath)
	if err != nil {
		return "", nil, err
	}
	return binarySHA256, promotion, nil
}
