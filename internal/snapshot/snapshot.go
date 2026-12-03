// Package snapshot collects a self-contained OpenAPI publication.
package snapshot

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/apicat/apicat/v3/internal/converter"
	"github.com/apicat/apicat/v3/internal/lint"
	"github.com/apicat/apicat/v3/internal/loader"
	"github.com/apicat/apicat/v3/internal/model"
	"go.yaml.in/yaml/v4"
)

const MaxBytes = 8 << 20
const MaxWireBytes = 32 << 20
const maxFiles = 512

type Bundle struct {
	Entry string            `json:"entry"`
	Files map[string]string `json:"files"`
}

var entries = []string{"openapi.yaml", "openapi.yml", "openapi.json"}

func Collect(ctx context.Context, dir string) (Bundle, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Bundle{}, err
	}
	defer root.Close()
	for _, entry := range entries {
		if _, err := root.Stat(entry); errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return Bundle{}, err
		}
		return collect(ctx, entry, func(name string, left int) (string, error) {
			// Neither a directory symlink nor a file symlink may redirect a publication
			// into workspace settings or another source tree.
			for p := name; p != "."; p = path.Dir(p) {
				info, err := root.Lstat(p)
				if err != nil {
					return "", err
				}
				if info.Mode()&fs.ModeSymlink != 0 {
					return "", fmt.Errorf("symbolic link: %s", p)
				}
			}
			f, err := root.Open(name)
			if err != nil {
				return "", err
			}
			defer f.Close()
			info, err := f.Stat()
			if err != nil {
				return "", err
			}
			if !info.Mode().IsRegular() || info.Size() > int64(left) {
				return "", fmt.Errorf("file is not regular or exceeds snapshot limit")
			}
			b, err := io.ReadAll(io.LimitReader(f, int64(left)+1))
			return string(b), err
		})
	}
	return Bundle{}, fmt.Errorf("no OpenAPI entry file in %s", dir)
}

func validName(name string) bool {
	if !fs.ValidPath(name) || !filepath.IsLocal(name) || strings.ContainsAny(name, "\\:\x00") {
		return false
	}
	for _, p := range strings.Split(name, "/") {
		if strings.HasPrefix(p, ".") {
			return false
		}
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".yaml", ".yml", ".json":
		return true
	}
	return false
}

func collect(ctx context.Context, entry string, read func(string, int) (string, error)) (Bundle, error) {
	out := Bundle{Entry: entry, Files: map[string]string{}}
	remaining := MaxBytes
	queue := []string{entry}
	seen := map[string]bool{entry: true}
	for len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			return Bundle{}, err
		}
		name := queue[0]
		queue = queue[1:]
		if !validName(name) {
			return Bundle{}, fmt.Errorf("invalid document path %q", name)
		}
		data, err := read(name, remaining)
		if err != nil {
			return Bundle{}, fmt.Errorf("%s: %w", name, err)
		}
		if len(data) > remaining || !utf8.ValidString(data) {
			return Bundle{}, fmt.Errorf("%s: snapshot exceeds size limit or is not UTF-8", name)
		}
		remaining -= len(data)
		out.Files[name] = data
		var node yaml.Node
		if err := yaml.Unmarshal([]byte(data), &node); err != nil {
			return Bundle{}, fmt.Errorf("%s: %w", name, err)
		}
		err = references(&node, func(ref string) error {
			u, err := url.Parse(ref)
			if err != nil || u.IsAbs() || u.Host != "" || u.RawQuery != "" || strings.HasPrefix(u.Path, "/") {
				return fmt.Errorf("reference must be relative to the document: %q", ref)
			}
			if u.Path == "" {
				return nil
			}
			target := path.Join(path.Dir(name), u.Path)
			if !validName(target) {
				return fmt.Errorf("reference outside document files: %q", ref)
			}
			if !seen[target] {
				if len(seen) >= maxFiles {
					return fmt.Errorf("too many referenced files")
				}
				seen[target] = true
				queue = append(queue, target)
			}
			return nil
		})
		if err != nil {
			return Bundle{}, fmt.Errorf("%s: %w", name, err)
		}
	}
	return out, nil
}

func references(n *yaml.Node, visit func(string) error) error {
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if k.Value == "$ref" || k.Value == "$dynamicRef" {
				if v.Kind != yaml.ScalarNode {
					return fmt.Errorf("invalid %s", k.Value)
				}
				if err := visit(v.Value); err != nil {
					return err
				}
			}
		}
	}
	for _, child := range n.Content {
		if err := references(child, visit); err != nil {
			return err
		}
	}
	return nil
}

// Render validates the same reference closure on the server as on the client.
func (b Bundle) Render(ctx context.Context) (*model.APIDoc, error) {
	if b.Entry != "openapi.yaml" && b.Entry != "openapi.yml" && b.Entry != "openapi.json" {
		return nil, errors.New("invalid OpenAPI entry")
	}
	checked, err := collect(ctx, b.Entry, func(name string, _ int) (string, error) {
		data, ok := b.Files[name]
		if !ok {
			return "", fs.ErrNotExist
		}
		return data, nil
	})
	if err != nil {
		return nil, err
	}
	if len(checked.Files) != len(b.Files) {
		return nil, errors.New("snapshot includes unreferenced files")
	}
	dir, err := os.MkdirTemp("", "apicat-snapshot-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	for name, data := range checked.Files {
		filename := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
			return nil, err
		}
		if err := os.WriteFile(filename, []byte(data), 0600); err != nil {
			return nil, err
		}
	}
	spec, err := loader.LoadSnapshot(dir, b.Entry)
	if err != nil {
		return nil, err
	}
	doc, err := converter.Convert(spec)
	if err != nil {
		return nil, err
	}
	lint.Annotate(doc)
	return doc, ctx.Err()
}
