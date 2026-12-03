package loader

import (
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/pb33f/libopenapi"
	"github.com/pb33f/libopenapi/datamodel"
	v3high "github.com/pb33f/libopenapi/datamodel/high/v3"
)

func Load(dir string) (*libopenapi.DocumentModel[v3high.Document], error) {
	return load(dir, findSpecFile(dir), nil)
}

// LoadSnapshot limits reference resolution to files in a validated publication.
func LoadSnapshot(dir, entry string) (*libopenapi.DocumentModel[v3high.Document], error) {
	return load(dir, filepath.Join(dir, entry), os.DirFS(dir))
}

func load(dir, specPath string, files fs.FS) (*libopenapi.DocumentModel[v3high.Document], error) {
	if specPath == "" {
		return nil, fmt.Errorf("no OpenAPI spec file found in %s (looking for openapi.yaml, openapi.yml, or openapi.json)", dir)
	}

	specBytes, err := os.ReadFile(specPath)
	if err != nil {
		return nil, fmt.Errorf("cannot read spec file %s: %w", specPath, err)
	}

	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve directory path: %w", err)
	}

	config := datamodel.NewDocumentConfiguration()
	config.BasePath = absDir
	config.LocalFS = files
	config.AllowFileReferences = true
	// Keep parser diagnostics separate from machine-readable CLI output.
	config.Logger = slog.New(slog.NewTextHandler(os.Stderr, nil))

	doc, err := libopenapi.NewDocumentWithConfiguration(specBytes, config)
	if err != nil {
		return nil, fmt.Errorf("cannot parse OpenAPI document: %w", err)
	}

	model, err := doc.BuildV3Model()
	if err != nil {
		return nil, fmt.Errorf("cannot build OpenAPI v3 model: %w", err)
	}
	if model == nil {
		return nil, fmt.Errorf("failed to build OpenAPI v3 model")
	}
	if model.Model.Info == nil {
		return nil, fmt.Errorf("OpenAPI document is missing info")
	}

	return model, nil
}

func findSpecFile(dir string) string {
	candidates := []string{"openapi.yaml", "openapi.yml", "openapi.json"}
	for _, name := range candidates {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}
