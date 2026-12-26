package backendmanagement

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/update"
)

func (manager *Manager) findExistingBinaries(ctx context.Context) ([]backendinventory.Installation, error) {
	var existing []backendinventory.Installation
	for _, binary := range manager.configured {
		path, found, err := locateBinary(binary.path)
		if err != nil {
			return nil, fmt.Errorf("find the configured %s binary: %w", binary.kind.DisplayName, err)
		}
		if !found {
			continue
		}
		installation, err := binary.describe(ctx, path)
		if err != nil {
			return nil, fmt.Errorf("read the configured %s binary: %w", binary.kind.DisplayName, err)
		}
		existing = append(existing, installation)
	}
	return existing, nil
}

func locateBinary(configuredPath string) (string, bool, error) {
	if strings.TrimSpace(configuredPath) == "" {
		return "", false, nil
	}
	path := configuredPath
	if launched, err := exec.LookPath(configuredPath); err == nil || errors.Is(err, exec.ErrDot) {
		path = launched
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", false, err
	}
	info, err := os.Stat(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	return absolute, err == nil && info.Mode().IsRegular(), err
}

func (binary configuredBinary) describe(ctx context.Context, path string) (backendinventory.Installation, error) {
	digest, size, err := backendinventory.DigestFile(ctx, path)
	if err != nil {
		return backendinventory.Installation{}, err
	}
	provenance := backendinventory.Provenance{Origin: backendinventory.OriginExisting, Trust: backendinventory.TrustExisting}
	if release, recorded := update.ReleaseOfInstalledBinary(binary.dataDir, binary.kind.ID, digest); recorded {
		provenance.Version, provenance.ReleaseID = release.Tag, release.ID
		if backendinventory.ValidateStoredURL(release.URL) == nil {
			provenance.SourceURL = release.URL
		}
	}
	provenance, err = provenance.Cleaned()
	return backendinventory.Installation{
		ID:         backendinventory.NewInstallationID(),
		BackendID:  binary.kind.ID,
		Provenance: provenance,
		Payloads:   []backendinventory.Payload{{Name: backendinventory.CleanFileName(filepath.Base(path)), SHA256: digest, SizeBytes: size}},
		SizeBytes:  size,
		Executable: path,
	}, err
}

func recordExistingBinaries(ctx context.Context, records backendinventory.Records, existing []backendinventory.Installation) error {
	history, err := records.Installations(ctx)
	if err != nil {
		return err
	}
	for _, found := range existing {
		if err := recordExistingBinary(ctx, records, history, found); err != nil {
			return err
		}
	}
	return nil
}

func recordExistingBinary(ctx context.Context, records backendinventory.Records, history []backendinventory.Installation, found backendinventory.Installation) error {
	recordedID := ""
	replaced := map[string]bool{}
	for _, earlier := range history {
		switch {
		case !isSameBinaryFile(earlier, found):
		case earlier.Payloads[0].SHA256 == found.Payloads[0].SHA256 && recordedID == "":
			recordedID = earlier.ID
			if err := records.SetFileState(ctx, earlier.ID, backendinventory.FilesReady); err != nil {
				return err
			}
		default:
			replaced[earlier.ID] = true
			if err := records.SetFileState(ctx, earlier.ID, backendinventory.FilesChanged); err != nil {
				return err
			}
		}
	}
	if recordedID == "" {
		recordedID = found.ID
		if err := addExistingBinary(ctx, records, found); err != nil {
			return err
		}
	}
	active, exists, err := records.Active(ctx, found.BackendID)
	if err != nil || (exists && !replaced[active.InstallationID]) {
		return err
	}
	return records.SetActive(ctx, found.BackendID, recordedID)
}

func isSameBinaryFile(earlier backendinventory.Installation, found backendinventory.Installation) bool {
	if earlier.Managed() || earlier.BackendID != found.BackendID || len(earlier.Payloads) != 1 {
		return false
	}
	return samePath(earlier.Executable, found.Executable)
}

func samePath(one string, other string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(one), filepath.Clean(other))
	}
	return filepath.Clean(one) == filepath.Clean(other)
}

func addExistingBinary(ctx context.Context, records backendinventory.Records, found backendinventory.Installation) error {
	if err := records.AddInstallation(ctx, found); err != nil {
		return err
	}
	subject := backendinventory.EventSubject{BackendID: found.BackendID, InstallationID: found.ID, Action: backendinventory.ActionRecordExisting}
	return records.AddEvent(ctx, subject, backendinventory.ResultSucceeded, "")
}
