package project

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type Binding struct {
	Server string `json:"server"`
	ID     string `json:"id"`
}

// ReadBinding returns nil for a project that has never been bound.
func ReadBinding(cwd string) (*Binding, error) {
	if _, err := DirFor(cwd); err != nil {
		return nil, err
	}
	name := filepath.Join(cwd, ".apicat", "setting.json")
	data, err := os.ReadFile(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var settings struct {
		Cloud *Binding `json:"cloud"`
	}
	if err = json.Unmarshal(data, &settings); err != nil {
		return nil, err
	}
	if settings.Cloud != nil && (settings.Cloud.Server == "" || settings.Cloud.ID == "") {
		return nil, fmt.Errorf("incomplete cloud binding in %s", name)
	}
	return settings.Cloud, nil
}

// Bind preserves the effective settings, including a fallback's relative spec_dir.
func Bind(cwd string, target Binding) error {
	dir := filepath.Join(cwd, ".apicat")
	release, err := LockFile(filepath.Join(dir, ".bind.lock"))
	if err != nil {
		return err
	}
	defer release()
	old, err := ReadBinding(cwd)
	if err != nil {
		return err
	}
	if old != nil {
		if *old == target {
			return nil
		}
		return fmt.Errorf("already bound to %s/projects/%s", old.Server, old.ID)
	}
	name := filepath.Join(dir, "setting.json")
	data, err := os.ReadFile(name)
	if errors.Is(err, os.ErrNotExist) {
		root, e := Root()
		if e != nil {
			return e
		}
		data, err = os.ReadFile(filepath.Join(root, Encode(cwd), "setting.json"))
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	settings := map[string]json.RawMessage{}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &settings); err != nil {
			return err
		}
	}
	settings["cloud"], err = json.Marshal(target)
	if err != nil {
		return err
	}
	return WriteJSON(name, settings)
}

// LockFile serializes CLI processes updating the same working copy.
func LockFile(name string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, os.ErrExist) {
		return nil, fmt.Errorf("another CLI operation holds %s; if it was interrupted and has exited, remove this lock", name)
	}
	if err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		os.Remove(name)
		return nil, err
	}
	return func() { os.Remove(name) }, nil
}

// WriteJSON replaces a private JSON file atomically.
func WriteJSON(name string, value any) error {
	dir := filepath.Dir(name)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".apicat-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), name)
}
