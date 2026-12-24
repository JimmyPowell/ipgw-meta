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
// The directories are local paths. Show them only to the local user.
type NotWritableError struct {
	Target UpdateTarget
	Dir    string
	// InstallRoot and BinDir are set for an installer layout. They can have
	// different owners, so both need a check before someone else updates them.
	InstallRoot, BinDir string
}

func (e *NotWritableError) Error() string {
	return "the " + string(e.Target) + " directory is not writable by the current user"
}

type updateTarget struct {
	kind UpdateTarget
	dir  string
}

// updateTargets lists the directories in the order the installer checks them.
func updateTargets(layout *installerLayout, resolvedExe string) []updateTarget {
	if layout == nil {
		return []updateTarget{{TargetProgramDir, filepath.Dir(resolvedExe)}}
	}
	return []updateTarget{
		{TargetInstallRoot, layout.installRoot},
		{TargetInstallRoot, filepath.Join(layout.installRoot, "versions")},
		{TargetBinDir, layout.binDir},
	}
}

func checkWritable(layout *installerLayout, resolvedExe string) error {
	for _, target := range updateTargets(layout, resolvedExe) {
		if directoryWritable(target.dir) {
			continue
		}
		denied := &NotWritableError{Target: target.kind, Dir: target.dir}
		if layout != nil {
			denied.InstallRoot, denied.BinDir = layout.installRoot, layout.binDir
		}
		return denied
	}
	return nil
}

// applyError classifies a failure after the verified files were ready. The
// directories are checked again because their permissions may have changed
// since the check before the download. ErrStateUnconfirmed is kept, because the
// same permission problem can also interrupt a rollback.
func applyError(ctx context.Context, err error, layout *installerLayout, resolvedExe string) error {
	result := installError(ctx, err)
	if ctx.Err() == nil {
		if denied := checkWritable(layout, resolvedExe); denied != nil {
			result = denied
		}
	}
	if errors.Is(err, ErrStateUnconfirmed) && !errors.Is(result, ErrStateUnconfirmed) {
		result = errors.Join(result, ErrStateUnconfirmed)
	}
	return result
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
