//go:build windows

package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestStoreWindowsLockUsesProtectedCurrentUserDACL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config", "config.yaml")
	if err := (&Store{Path: path}).Save(Default()); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	assertCurrentUserOnlyACL(t, filepath.Dir(path), true)
	assertCurrentUserOnlyACL(t, path, false)
	assertCurrentUserOnlyACL(t, path+".lock", false)
}

// Inspect the create result before verification could upgrade a legacy lock.
func TestStoreWindowsLockProtectedAtCreation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config", "config.yaml")
	if err := EnsurePrivateDirectory(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
	h, user, err := openWindowsLockHandle(path+".lock", 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	owner, _, err := sd.Owner()
	if err != nil || owner == nil || !owner.Equals(user) || !legacyPrivateLock(sd, user) {
		t.Fatal("new config lock must be owned by and grant full control only to the current user")
	}
	if err := validateRestrictedPasswordDACL(h); err != nil {
		t.Fatalf("new lock before verification: %v", err)
	}
}

func testWindowsDACL(t *testing.T, path string) string {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	return sd.String()
}

func TestStoreWindowsLockLegacyReuse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config", "config.yaml")
	if err := EnsurePrivateDirectory(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
	lock := path + ".lock"
	if err := os.WriteFile(lock, nil, 0600); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(lock)
	if err != nil {
		t.Fatal(err)
	}
	inherited := testWindowsDACL(t, lock)
	store := &Store{Path: path}
	if err := store.Save(Default()); err != nil {
		t.Fatal(err)
	}
	assertCurrentUserOnlyACL(t, lock, false)
	protected := testWindowsDACL(t, lock)
	if protected == inherited {
		t.Fatal("expected legacy lock to be upgraded in place")
	}
	if err := store.Save(Default()); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(lock)
	if err != nil || !os.SameFile(before, after) || protected != testWindowsDACL(t, lock) {
		t.Fatal("lock replaced or permissions changed on reuse")
	}
	if _, ok, err := store.Load(); err != nil || !ok {
		t.Fatalf("read after reuse: found=%v err=%v", ok, err)
	}
}

func TestStoreWindowsLockRejectsUnsafeFiles(t *testing.T) {
	for _, kind := range []string{"broad", "hardlink"} {
		t.Run(kind, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "config")
			if err := EnsurePrivateDirectory(dir); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "config.yaml")
			lock := path + ".lock"
			if err := os.WriteFile(lock, []byte("unchanged"), 0600); err != nil {
				t.Fatal(err)
			}
			if kind == "broad" {
				setWindowsTestDACLWithWorld(t, lock)
			} else if err := os.Link(lock, filepath.Join(dir, "other")); err != nil {
				t.Skipf("hard links unavailable: %v", err)
			}
			before := testWindowsDACL(t, lock)
			if err := (&Store{Path: path}).Save(Default()); err == nil {
				t.Fatal("accepted an unsafe lock")
			}
			data, err := os.ReadFile(lock)
			if err != nil || string(data) != "unchanged" || before != testWindowsDACL(t, lock) {
				t.Fatal("rejected lock was modified")
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatal("published config after rejecting the lock")
			}
		})
	}
}

func TestPrivateWritesWindowsPreserveDirectory(t *testing.T) {
	for _, kind := range []string{"existing", "inherited", "broad"} {
		t.Run(kind, func(t *testing.T) {
			base := filepath.Join(t.TempDir(), "base")
			if err := EnsurePrivateDirectory(base); err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(base, "config")
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "existing":
				// A valid directory with file-only inheritance. Reapplying
				// the normal directory ACL would also add container inheritance.
				if err := setCurrentUserOnlyACL(dir, windows.OBJECT_INHERIT_ACE); err != nil {
					t.Fatal(err)
				}
			case "broad":
				setWindowsTestDACLWithWorld(t, dir)
			}
			before := testWindowsDACL(t, dir)
			path := filepath.Join(dir, "state")
			for _, write := range []func() error{
				func() error { return WritePrivateFile(path, []byte("first")) },
				func() error { return WritePrivateFile(path, []byte("next")) },
				func() error { return writeExclusiveMigrationFile(path+".pending", nil) },
			} {
				if err := write(); (err == nil) != (kind == "existing") {
					t.Fatalf("unexpected write result: %v", err)
				}
				if before != testWindowsDACL(t, dir) {
					t.Fatal("private write changed the parent DACL")
				}
			}
			if kind == "existing" {
				for _, name := range []string{path, path + ".lkg", path + ".pending"} {
					assertCurrentUserOnlyACL(t, name, false)
				}
				assertFileValue(t, path+".lkg", "first")
			} else if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
				t.Fatal("wrote to an invalid directory")
			}
		})
	}
}

func TestStoreLoadWindowsRejectsConfigReparsePoint(t *testing.T) {
	base := filepath.Join(t.TempDir(), "config")
	targetPath := filepath.Join(base, "target.yaml")
	if err := (&Store{Path: targetPath}).Save(Default()); err != nil {
		t.Fatalf("save target config: %v", err)
	}
	linkPath := filepath.Join(base, "linked.yaml")
	if err := os.Symlink(targetPath, linkPath); err != nil {
		t.Skipf("Windows file symlink creation is unavailable: %v", err)
	}
	if _, _, err := (&Store{Path: linkPath}).Load(); err == nil {
		t.Fatal("Load() accepted a config reparse point")
	}
}

func TestStoreLoadWindowsRejectsDirectoryReparsePoint(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	path := filepath.Join(target, "config.yaml")
	if err := (&Store{Path: path}).Save(Default()); err != nil {
		t.Fatalf("save target config: %v", err)
	}
	link := filepath.Join(root, "linked")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("Windows directory symlink creation is unavailable: %v", err)
	}
	if _, _, err := (&Store{Path: filepath.Join(link, "config.yaml")}).Load(); err == nil {
		t.Fatal("Load() accepted a directory reparse point")
	}
}

func TestStoreLoadWindowsRejectsDirectoryAsConfig(t *testing.T) {
	base := filepath.Join(t.TempDir(), "config")
	path := filepath.Join(base, "initial.yaml")
	if err := (&Store{Path: path}).Save(Default()); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	directory := filepath.Join(base, "directory.yaml")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatalf("create directory: %v", err)
	}
	if _, _, err := (&Store{Path: directory}).Load(); err == nil {
		t.Fatal("Load() accepted a directory as config")
	}
}

func TestStoreLoadWindowsRejectsUntrustedDirectoryDACL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config", "config.yaml")
	store := &Store{Path: path}
	if err := store.Save(Default()); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	setWindowsTestDACLWithWorld(t, filepath.Dir(path))
	if _, _, err := store.Load(); err == nil {
		t.Fatal("Load() accepted an untrusted config directory DACL")
	}
	if err := store.Save(Default()); err == nil {
		t.Fatal("Save() accepted an untrusted config directory DACL")
	}
}

func TestStoreLoadWindowsRejectsUntrustedConfigDACL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config", "config.yaml")
	store := &Store{Path: path}
	if err := store.Save(Default()); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	setWindowsTestDACLWithWorld(t, path)
	if _, _, err := store.Load(); err == nil {
		t.Fatal("Load() accepted an untrusted config file DACL")
	}
	if err := store.Save(Default()); err == nil {
		t.Fatal("Save() replaced a config with an untrusted DACL")
	}
}

// Directory junctions also work on Windows without file symlink privileges.
func TestStoreWindowsLockRejectsJunction(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "config")
	target := filepath.Join(dir, "target")
	if err := EnsurePrivateDirectory(target); err != nil {
		t.Fatal(err)
	}
	// Keep paths supplied to cmd constant, even if TEMP contains shell characters.
	cmd := exec.Command("cmd.exe", "/d", "/c", "mklink", "/J", "config.yaml.lock", "target")
	cmd.Dir = dir
	if err := cmd.Run(); err != nil {
		t.Skipf("directory junctions unavailable: %v", err)
	}
	path := filepath.Join(dir, "config.yaml")
	link := path + ".lock"
	if err := validateRestrictedWindowsParents([]string{link}); err == nil {
		t.Fatal("accepted a junction as a config parent")
	}
	before := testWindowsDACL(t, target)
	if err := (&Store{Path: path}).Save(Default()); err == nil {
		t.Fatal("accepted a junction as a lock")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) || before != testWindowsDACL(t, target) {
		t.Fatal("published config or changed the junction target")
	}
}

func TestStoreSaveWindowsRejectsLockReparsePoint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config", "config.yaml")
	store := &Store{Path: path}
	if err := store.Save(Default()); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	lockPath := path + ".lock"
	if err := os.Remove(lockPath); err != nil {
		t.Fatalf("remove persistent lock: %v", err)
	}
	target := filepath.Join(filepath.Dir(path), "lock-target")
	if err := os.WriteFile(target, nil, 0o600); err != nil {
		t.Fatalf("write lock target: %v", err)
	}
	if err := restrictPrivateFile(target, 0o600); err != nil {
		t.Fatalf("protect lock target: %v", err)
	}
	if err := os.Symlink(target, lockPath); err != nil {
		t.Skipf("Windows file symlink creation is unavailable: %v", err)
	}
	if err := store.Save(Default()); err == nil {
		t.Fatal("Save() accepted a lock reparse point")
	}
}

func setWindowsTestDACLWithWorld(t *testing.T, path string) {
	t.Helper()
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatalf("read current user: %v", err)
	}
	world, err := windows.CreateWellKnownSid(windows.WinWorldSid)
	if err != nil {
		t.Fatalf("create world SID: %v", err)
	}
	entries := []windows.EXPLICIT_ACCESS{
		{
			AccessPermissions: windows.GENERIC_ALL,
			AccessMode:        windows.GRANT_ACCESS,
			Inheritance:       windows.NO_INHERITANCE,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  windows.TRUSTEE_IS_USER,
				TrusteeValue: windows.TrusteeValueFromSID(user.User.Sid),
			},
		},
		{
			AccessPermissions: windows.GENERIC_READ,
			AccessMode:        windows.GRANT_ACCESS,
			Inheritance:       windows.NO_INHERITANCE,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  windows.TRUSTEE_IS_WELL_KNOWN_GROUP,
				TrusteeValue: windows.TrusteeValueFromSID(world),
			},
		},
	}
	acl, err := windows.ACLFromEntries(entries, nil)
	if err != nil {
		t.Fatalf("build test ACL: %v", err)
	}
	if err := windows.SetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil,
		nil,
		acl,
		nil,
	); err != nil {
		t.Fatalf("set untrusted test DACL: %v", err)
	}
}

func TestSharedLockWindowsProtectsInheritedAndRejectsBroadDACL(t *testing.T) {
	dir := t.TempDir()
	if err := RestrictPrivateDirectory(dir); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "routes.lock")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	f, err := OpenPrivateLockFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	assertCurrentUserOnlyACL(t, path, false)
	setWindowsTestDACLWithWorld(t, path)
	if f, err = OpenPrivateLockFile(path); err == nil {
		f.Close()
		t.Fatal("accepted a broad lock DACL")
	}
}

func TestSharedLockWindowsCreationAndReuse(t *testing.T) {
	dir := t.TempDir()
	if err := RestrictPrivateDirectory(dir); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "routes.lock")
	first, err := OpenPrivateLockFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	assertCurrentUserOnlyACL(t, path, false)
	sd, err := windows.GetSecurityInfo(windows.Handle(first.Fd()), windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	if owner, _, err := sd.Owner(); err != nil || owner == nil || !owner.Equals(user.User.Sid) {
		t.Fatalf("new lock owner is not the current user (elevated=%t)", windows.GetCurrentProcessToken().IsElevated())
	}
	const exclusive = windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY
	if err := windows.LockFileEx(windows.Handle(first.Fd()), exclusive, 0, 1, 0, &windows.Overlapped{}); err != nil {
		t.Fatal(err)
	}
	second, err := OpenPrivateLockFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if err := windows.LockFileEx(windows.Handle(second.Fd()), exclusive, 0, 1, 0, &windows.Overlapped{}); err != windows.ERROR_LOCK_VIOLATION {
		t.Fatalf("second acquisition of live lock = %v", err)
	}
}

func TestLegacyPrivateLockWindows(t *testing.T) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	user := u.User.Sid
	sid := user.String()
	for _, tc := range []struct {
		name, descriptor string
		want             bool
	}{
		{"user inherited", "O:" + sid + "D:AI(A;ID;FA;;;" + sid + ")", true},
		{"elevated inherited", "O:BAD:AI(A;ID;FA;;;" + sid + ")", true},
		{"elevated protected", "O:BAD:P(A;;FA;;;" + sid + ")", true},
		{"unrelated owner", "O:SYD:P(A;;FA;;;" + sid + ")", false},
		{"group only", "O:BAD:P(A;;FA;;;BA)", false},
		{"partial grant", "O:BAD:P(A;;FR;;;" + sid + ")", false},
		{"inherited broad", "O:" + sid + "D:AI(A;ID;FA;;;" + sid + ")(A;ID;FR;;;WD)", false},
		{"elevated broad", "O:BAD:P(A;;FA;;;" + sid + ")(A;;FR;;;WD)", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sd, err := windows.SecurityDescriptorFromString(tc.descriptor)
			if err != nil {
				t.Fatal(err)
			}
			if got := legacyPrivateLock(sd, user); got != tc.want {
				t.Fatalf("legacyPrivateLock = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestSharedLockWindowsRejectsHardLink(t *testing.T) {
	dir := t.TempDir()
	if err := RestrictPrivateDirectory(dir); err != nil {
		t.Fatal(err)
	}
	target, path := filepath.Join(dir, "other"), filepath.Join(dir, "routes.lock")
	if err := os.WriteFile(target, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(target, path); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	if f, err := OpenPrivateLockFile(path); err == nil {
		f.Close()
		t.Fatal("accepted lock with multiple hard links")
	}
}
