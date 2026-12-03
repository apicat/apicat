package snapshot

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestReadOriginalOperationAndReferences(t *testing.T) {
	b := Bundle{Entry: "openapi.yaml", Files: map[string]string{
		"openapi.yaml": `openapi: 3.1.0
info: {title: Shop, version: '1'}
servers: [{url: 'https://example.com'}]
security: [{auth: []}]
components: {securitySchemes: {auth: {type: http, scheme: bearer}}}
paths: {'/orders': {$ref: './paths/orders.yaml#/Item'}}
`,
		"paths/orders.yaml": `Item:
  parameters: [{name: locale, in: query, schema: {type: string}}]
  get: {operationId: listOrders}
  post:
    operationId: createOrder
    x-business-rule: preserve me
    x-service-date: 2026-12-03
    responses:
      201:
        description: Created
        content: {application/json: {schema: {$ref: '../schemas/types.yaml#/Order~1v1'}}}
`,
		"schemas/types.yaml": `Order/v1: {type: object, properties: {parent: {$ref: '#/Order~1v1'}, sku: {const: ABC}}}
Unrelated: {description: MUST-NOT-APPEAR}
`}}
	result, err := b.Operation(context.Background(), "POST", "/orders")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"x-business-rule", `"x-service-date":"2026-12-03"`, "201", "schemas/types.yaml#/Order~1v1", "paths/orders.yaml", "ABC", "locale", "bearer", "https://example.com"} {
		if !strings.Contains(string(data), s) {
			t.Fatalf("missing %s: %s", s, data)
		}
	}
	if strings.Contains(string(data), "MUST-NOT-APPEAR") || strings.Contains(string(data), "listOrders") || len(result.References) != 1 {
		t.Fatalf("unexpected selection: %s", data)
	}
}
