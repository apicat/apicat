package cloud

import (
	"context"
	"encoding/json"

	"github.com/apicat/apicat/v3/internal/snapshot"
	"github.com/labstack/echo/v5"
)

type operationSummary struct {
	RouteID     string `json:"routeId"`
	OperationID string `json:"operationId,omitempty"`
	Method      string `json:"method"`
	Path        string `json:"path"`
	Summary     string `json:"summary,omitempty"`
}

func (s *service) readOperations(c *echo.Context) error {
	_, p, err := s.access(c)
	if err != nil {
		return err
	}
	if p.Revision == 0 {
		return fail(404, "项目尚未发布文档", nil)
	}
	ctx := c.Request().Context()
	data, err := s.objects.get(ctx, p.key)
	if err != nil {
		return err
	}
	result, err := publishedOperations(ctx, data, p, c.Param("route"))
	if err != nil {
		return err
	}
	return c.JSON(200, result)
}

func publishedOperations(ctx context.Context, data []byte, p projectInfo, route string) (any, error) {
	// Only decode the fields needed for the catalog. The saved UI model can
	// include large expanded schemas, which the CLI never needs to transfer.
	var stored struct {
		Source   json.RawMessage `json:"source"`
		Document struct {
			TagGroups []struct{ Endpoints []operationSummary }
		}
	}
	if err := json.Unmarshal(data, &stored); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	ops := []operationSummary{}
	for _, g := range stored.Document.TagGroups {
		for _, op := range g.Endpoints {
			if seen[op.RouteID] {
				continue
			}
			seen[op.RouteID] = true
			if route == op.RouteID {
				var source snapshot.Bundle
				if err := json.Unmarshal(stored.Source, &source); err != nil {
					return nil, err
				}
				detail, err := source.Operation(ctx, op.Method, op.Path)
				if err != nil {
					return nil, err
				}
				return map[string]any{"project": p.Name, "revision": p.Revision, "endpoint": op, "operation": detail}, nil
			}
			ops = append(ops, op)
		}
	}
	if route != "" {
		return nil, fail(404, "接口不存在", nil)
	}
	return map[string]any{"project": p.Name, "revision": p.Revision, "endpoints": ops}, nil
}
