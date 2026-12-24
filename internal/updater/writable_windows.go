package updater

import "os"

// Windows has no cheap effective-access query, so create and remove a file.
func directoryWritable(dir string) bool {
	probe, err := os.CreateTemp(dir, ".ipgw-meta-write-check-*")
	if err != nil {
		return false
	}
	_ = probe.Close()
	_ = os.Remove(probe.Name())
	return true
}

func systemOwned(string) bool { return false }
