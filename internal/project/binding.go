package project

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

type Binding struct {
	Server string `json:"server"`
	ID     string `json:"id"`
}

// LocalSettings reads only this working copy's cloud relationships.
func LocalSettings(cwd string) (Settings, error) {
	name := filepath.Join(cwd, ".apicat", "setting.json")
	settings, _, err := readSettings(name)
	if err == nil && settings.Cloud != nil && (settings.Cloud.Server == "" || settings.Cloud.ID == "") {
		return Settings{}, fmt.Errorf("incomplete cloud binding in %s", name)
	}
	return settings, err
}
func ReadBinding(cwd string) (*Binding, error) {
	settings, err := LocalSettings(cwd)
	return settings.Cloud, err
}

var aliasPattern = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,63}$`)

func AddDependency(cwd, alias string, target Binding) error {
	if !aliasPattern.MatchString(alias) || alias == "self" {
		return fmt.Errorf("invalid dependency alias %q", alias)
	}
	return setTarget(cwd, alias, target)
}
func Bind(cwd string, target Binding) error { return setTarget(cwd, "self", target) }

// CreateBinding reserves the local binding while create obtains the new project ID.
// A nonzero binding with an error means creation succeeded but saving it failed.
func CreateBinding(cwd string, create func() (Binding, error)) (Binding, error) {
	var created Binding
	err := withSettings(cwd, func(name string, settings Settings) error {
		if settings.Cloud != nil {
			return fmt.Errorf("already bound to %s/projects/%s", settings.Cloud.Server, settings.Cloud.ID)
		}
		target, err := create()
		if err != nil {
			return err
		}
		created = target
		settings.Cloud = &target
		return WriteJSON(name, settings)
	})
	return created, err
}

func setTarget(cwd, alias string, target Binding) error {
	return withSettings(cwd, func(name string, settings Settings) error {
		var prev *Binding
		if alias == "self" {
			prev = settings.Cloud
			settings.Cloud = &target
		} else {
			if old, ok := settings.Dependencies[alias]; ok {
				prev = &old
			}
			if settings.Dependencies == nil {
				settings.Dependencies = map[string]Binding{}
			}
			settings.Dependencies[alias] = target
		}
		if prev != nil {
			if *prev == target {
				return nil
			}
			return fmt.Errorf("%s already bound to %s/projects/%s", alias, prev.Server, prev.ID)
		}
		return WriteJSON(name, settings)
	})
}

func withSettings(cwd string, update func(string, Settings) error) error {
	dir := filepath.Join(cwd, ".apicat")
	release, err := LockFile(filepath.Join(dir, ".bind.lock"))
	if err != nil {
		return err
	}
	defer release()
	name := filepath.Join(dir, "setting.json")
	settings, found, err := readSettings(name)
	if err != nil {
		return err
	}
	if !found {
		root, err := Root()
		if err != nil {
			return err
		}
		fallback, _, err := readSettings(filepath.Join(root, Encode(cwd), "setting.json"))
		if err != nil {
			return err
		}
		settings.SpecDir = fallback.SpecDir
	}
	return update(name, settings)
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
