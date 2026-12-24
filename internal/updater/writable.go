package updater

import (
	"context"
	"errors"
	"path/filepath"
)

// UpdateTarget names a directory that an update has to modify.
type UpdateTarget string

const (
	TargetInstallRoot UpdateTarget = "install_root" // versions and the active link of an installer layout
	TargetBinDir      UpdateTarget = "bin_dir"      // command entries of an installer layout
	TargetProgramDir  UpdateTarget = "program_dir"  // the directory of a standalone copy
)

// NotWritableError reports a directory that the current user cannot modify.
// Dir and Command contain local paths. Show them only to the local user.
type NotWritableError struct {
	Target UpdateTarget
	Dir    string
	// SystemOwned reports that the directory belongs to the system administrator.
	SystemOwned bool
	// Command is an entry of this installation. Updating with it keeps the same paths.
	Command string
}

func (e *NotWritableError) Error() string {
	return "the " + string(e.Target) + " directory is not writable by the current user"
}

type updateTarget struct {
	kind    UpdateTarget
	dir     string
	command string
}

// updateTargets lists the directories in the order the installer checks them.
func updateTargets(layout *installerLayout, resolvedExe, goos string) []updateTarget {
	if layout == nil {
		return []updateTarget{{TargetProgramDir, filepath.Dir(resolvedExe), resolvedExe}}
	}
	command := filepath.Join(layout.binDir, expectedBinaryNames(goos)[1])
	return []updateTarget{
		{TargetInstallRoot, layout.installRoot, command},
		{TargetInstallRoot, filepath.Join(layout.installRoot, "versions"), command},
		{TargetBinDir, layout.binDir, command},
	}
}

func checkWritable(targets []updateTarget) error {
	for _, target := range targets {
		if !directoryWritable(target.dir) {
			return &NotWritableError{
				Target: target.kind, Dir: target.dir, Command: target.command,
				SystemOwned: systemOwned(target.dir),
			}
		}
	}
	return nil
}

// applyError classifies a failure after the verified files were ready. The
// directories are checked again because their permissions may have changed
// since the check before the download.
func applyError(ctx context.Context, err error, targets []updateTarget) error {
	if ctx.Err() == nil {
		if denied := checkWritable(targets); denied != nil {
			return denied
		}
	}
	return installError(ctx, err)
}

// installError marks a local failure, unless the user canceled the update or
// err already has a more precise class.
func installError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	for _, known := range []error{
		ErrUnsafeLayout, ErrChecksumMismatch, ErrManifestInvalid, ErrArchiveUnsafe, ErrSizeLimitExceeded,
	} {
		if errors.Is(err, known) {
			return err
		}
	}
	return errors.Join(ErrInstallFailed, err)
}
