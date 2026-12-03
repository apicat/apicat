package cloudcli

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/apicat/apicat/v3/internal/snapshot"
)

type fileChange struct {
	name          string
	before, after fileVersion
}

func readLocal(root *os.Root, name string) (fileVersion, error) {
	data, err := snapshot.ReadSource(root, name, snapshot.MaxBytes)
	if errors.Is(err, os.ErrNotExist) {
		return fileVersion{}, nil
	}
	return fileVersion{data, err == nil}, err
}

func planPull(ctx context.Context, root *os.Root, base, remote snapshot.Bundle, protectsSettings bool) ([]fileChange, []string, error) {
	names := maps.Clone(remote.Files)
	maps.Copy(names, base.Files)
	var changes []fileChange
	var conflicts []string
	caseConflicts, err := caseAliases(root, base.Files, remote.Files)
	if err != nil {
		return nil, nil, err
	}
	// A different active entry may shadow or be shadowed by the new entry.
	// Preserve the maintainer's choice on a first checkout or upstream rename.
	if base.Entry != remote.Entry {
		for _, entry := range []string{"openapi.yaml", "openapi.yml", "openapi.json"} {
			v, err := readLocal(root, entry)
			if err != nil {
				return nil, nil, err
			}
			if !v.exists {
				continue
			}
			if entry != base.Entry && entry != remote.Entry {
				conflicts = append(conflicts, entry)
			}
			break
		}
	}
	localBytes := 0
	for _, name := range slices.Sorted(maps.Keys(names)) {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if protectsSettings && strings.EqualFold(name, "setting.json") {
			return nil, nil, fmt.Errorf("source %q overlaps local project settings; select a separate spec directory", name)
		}
		if caseConflicts[name] {
			conflicts = append(conflicts, name)
			continue
		}
		local, err := readLocal(root, name)
		if err != nil {
			return nil, nil, err
		}
		localBytes += len(local.text)
		if localBytes > 3*snapshot.MaxBytes {
			return nil, nil, fmt.Errorf("local document files exceed merge size limit")
		}
		merged, ok := mergeFile(version(base.Files, name), local, version(remote.Files, name))
		if !ok {
			conflicts = append(conflicts, name)
		} else if merged != local {
			changes = append(changes, fileChange{name, local, merged})
		}
	}
	return changes, conflicts, nil
}

// On a case-insensitive disk, deleting the old spelling of a renamed source
// would also delete the new one. Leave both spellings for explicit review.
func caseAliases(root *os.Root, snapshots ...map[string]string) (map[string]bool, error) {
	first := map[string]string{}
	aliases := map[string]bool{}
	var unrepresentable error
	for _, files := range snapshots {
		seen := map[string]string{}
		for name := range files {
			key := strings.ToLower(name)
			if previous, ok := seen[key]; ok {
				unrepresentable = fmt.Errorf("snapshot contains both %q and %q; select a case-sensitive spec directory", name, previous)
			}
			seen[key] = name
			if previous, ok := first[key]; ok && previous != name {
				aliases[previous], aliases[name] = true, true
			} else {
				first[key] = name
			}
		}
	}
	if len(aliases) == 0 {
		return nil, nil
	}
	name := ".apicat-case-" + rand.Text()
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	defer root.Remove(name)
	if err := f.Close(); err != nil {
		return nil, err
	}
	_, err = root.Lstat(strings.ToUpper(name))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return aliases, unrepresentable
}

func applyChange(root *os.Root, change fileChange) error {
	name := change.name
	current, err := readLocal(root, name)
	if err != nil {
		return err
	}
	if current == change.after {
		return nil
	}
	if current != change.before {
		return fmt.Errorf("%s changed during pull; retry pull", name)
	}
	if !change.after.exists {
		return root.Remove(name)
	}
	dir := filepath.Dir(name)
	if err := root.MkdirAll(dir, 0700); err != nil {
		return err
	}
	perm := os.FileMode(0600)
	if current.exists {
		info, err := root.Lstat(name)
		if err != nil {
			return err
		}
		perm = info.Mode().Perm()
	}
	temp := filepath.Join(dir, ".apicat-pull-"+rand.Text())
	f, err := root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	defer root.Remove(temp)
	_, err = f.WriteString(change.after.text)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	// An editor may have saved while this file was being staged.
	current, err = readLocal(root, name)
	if err != nil {
		return err
	}
	if current != change.before {
		return fmt.Errorf("%s changed during pull; retry pull", name)
	}
	return root.Rename(temp, name)
}

// The comparison copies live in private CLI state, outside the published tree.
func saveComparison(dir string, base, remote snapshot.Bundle) error {
	// Install a complete, immutable pair once. A retry cannot truncate an
	// existing comparison or follow links introduced below its directory.
	if _, err := os.Lstat(dir); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	stage, err := os.MkdirTemp(filepath.Dir(dir), ".apicat-merge-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	for side, bundle := range map[string]snapshot.Bundle{"base": base, "remote": remote} {
		dest := filepath.Join(stage, side)
		if err := os.MkdirAll(dest, 0700); err != nil {
			return err
		}
		for name, data := range bundle.Files {
			target := filepath.Join(dest, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
				return err
			}
			if err := os.WriteFile(target, []byte(data), 0600); err != nil {
				return err
			}
		}
	}
	return os.Rename(stage, dir)
}
