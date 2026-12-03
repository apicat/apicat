package snapshot

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

const sample = `openapi: 3.1.0
info: {title: Orders, version: '1'}
paths:
  /orders:
    get:
      operationId: listOrders
      responses:
        '200':
          description: Success
          content:
            application/json:
              schema: {$ref: './schemas/order.yaml#/Order'}
`

func TestPublicationContainsOnlyReferencedFiles(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string]string{"openapi.yaml": sample, "schemas/order.yaml": "Order: {type: string}", ".apicat/workspace.json": "{}", "unused.yaml": "unused: value"} {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	b, err := Collect(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Files) != 2 || b.Entry != "openapi.yaml" {
		t.Fatalf("unexpected files: %v", b)
	}
	doc, err := b.Render(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if doc.Title != "Orders" || len(doc.TagGroups) != 1 {
		t.Fatalf("unexpected document: %+v", doc)
	}
	delete(b.Files, "schemas/order.yaml")
	if _, err := b.Render(context.Background()); err == nil {
		t.Fatal("missing source accepted")
	}
	b.Files["schemas/order.yaml"] = "Order: {type: string}"
	b.Files["unused.json"] = "{}"
	if _, err := b.Render(context.Background()); err == nil {
		t.Fatal("unreferenced source accepted")
	}
}
