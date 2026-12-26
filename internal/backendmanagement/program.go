package backendmanagement

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"tensors-router/internal/backendarchive"
	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
)

const windowsProgramSuffix = ".exe"

func (manager *Manager) programName(kind backendkind.Kind) string {
	if manager.platform.OS == "windows" {
		return kind.ExecutableName + windowsProgramSuffix
	}
	return kind.ExecutableName
}

const programPayload = 0

func (manager *Manager) unpackAll(ctx context.Context, staging *backendinventory.Staging, payloads []backendinventory.Payload, kind backendkind.Kind) (string, error) {
	executable, err := manager.unpack(ctx, staging, payloads[programPayload].Name, kind)
	if err != nil {
		return "", err
	}
	for number := programPayload + 1; number < len(payloads); number++ {
		if err := manager.unpackCompanion(ctx, staging, number, payloads[number].Name, path.Dir(executable)); err != nil {
			return "", fmt.Errorf("add %s to the backend: %w", payloads[number].Name, err)
		}
	}
	return executable, nil
}

func (manager *Manager) unpackCompanion(ctx context.Context, staging *backendinventory.Staging, number int, name string, programFolder string) error {
	companion, err := backendarchive.Inspect(ctx, staging.PayloadPath(number), backendarchive.DetectFormat(name), backendarchive.DefaultLimits())
	if err != nil {
		return err
	}
	available, err := manager.measureSpace.Require(manager.directory.Path(), companion.UnpackedBytes())
	if err != nil {
		return err
	}
	tree, err := staging.OpenTree()
	if err != nil {
		return err
	}
	defer tree.Close()
	destination, err := tree.OpenRoot(filepath.FromSlash(programFolder))
	if err != nil {
		return err
	}
	defer destination.Close()
	_, isWrapped := companion.TopLevelDirectory()
	return companion.Extract(ctx, backendarchive.Extraction{Destination: destination, StripTopLevelDirectory: isWrapped, AvailableBytes: available, RefuseChangedFiles: true})
}

func (manager *Manager) unpack(ctx context.Context, staging *backendinventory.Staging, payloadName string, kind backendkind.Kind) (string, error) {
	format := backendarchive.DetectFormat(payloadName)
	if format == backendarchive.FormatNone {
		return manager.programName(kind), staging.UsePayloadAsProgram(programPayload, manager.programName(kind))
	}
	archive, err := backendarchive.Inspect(ctx, staging.PayloadPath(programPayload), format, backendarchive.DefaultLimits())
	if err != nil {
		return "", fmt.Errorf("read the backend archive: %w", err)
	}
	executable, found := archive.FindExecutable(backendarchive.ExecutableSearch{
		MatchesFileName: func(fileName string) bool {
			return strings.EqualFold(strings.TrimSuffix(strings.ToLower(fileName), windowsProgramSuffix), kind.ExecutableName)
		},
		IsPreferredPath: func(archivePath string) bool { return path.Base(archivePath) == manager.programName(kind) },
	})
	if !found {
		return "", fmt.Errorf("the backend archive does not contain %s", manager.programName(kind))
	}
	available, err := manager.measureSpace.Require(manager.directory.Path(), archive.UnpackedBytes())
	if err != nil {
		return "", err
	}
	tree, err := staging.OpenTree()
	if err != nil {
		return "", err
	}
	defer tree.Close()
	if err := archive.Extract(ctx, backendarchive.Extraction{Destination: tree, AvailableBytes: available}); err != nil {
		return "", fmt.Errorf("unpack the backend archive: %w", err)
	}
	return executable, nil
}

func (manager *Manager) checkProgram(tree *os.Root, executable string) error {
	program, err := tree.Open(filepath.FromSlash(executable))
	if err != nil {
		return err
	}
	defer program.Close()
	if err := backendinventory.CheckExecutable(program, manager.platform); err != nil {
		return fmt.Errorf("%s cannot be used: %w", executable, err)
	}
	return tree.Chmod(filepath.FromSlash(executable), 0o755)
}
