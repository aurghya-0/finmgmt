// Package config resolves where finmgmt keeps its data.
package config

import (
	"os"
	"path/filepath"
)

// DirName is the folder created under the home directory.
const DirName = "finmgmt"

// DataDir returns the directory where finmgmt stores its data, creating it if
// needed. It defaults to ~/finmgmt and can be overridden with FINMGMT_DIR.
func DataDir() (string, error) {
	if dir := os.Getenv("FINMGMT_DIR"); dir != "" {
		return ensure(dir)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return ensure(filepath.Join(home, DirName))
}

// DBPath returns the location of the SQLite database file.
func DBPath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "finmgmt.db"), nil
}

func ensure(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	_ = os.Chmod(dir, 0o700)
	return dir, nil
}
