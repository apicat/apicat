package cloud

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/apicat/apicat/v3/internal/model"
	"github.com/apicat/apicat/v3/internal/snapshot"
	"github.com/labstack/echo/v5"
)

// A source response always pairs one immutable object with its recorded revision.
func (s *service) source(c *echo.Context) error {
	who, p, err := s.access(c)
	if err != nil {
		return err
	}
	if p.Revision == 0 {
		return fail(404, "项目尚未发布文档", nil)
	}
	ctx := c.Request().Context()
	revision, key := p.Revision, p.key
	if raw := c.QueryParam("revision"); raw != "" {
		revision, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || revision < 1 {
			return errInvalid
		}
		key, err = s.store.memberRevision(ctx, who.ID, p.ID, revision)
		if err != nil {
			return err
		}
	}
	data, err := s.objects.get(ctx, key)
	if err != nil {
		return err
	}
	var stored struct{ Source json.RawMessage }
	if err := json.Unmarshal(data, &stored); err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"revision": revision, "source": stored.Source})
}

type publication struct {
	Source   snapshot.Bundle `json:"source"`
	Document *model.APIDoc   `json:"document"`
}
type publishInput struct {
	CopyID string          `json:"copyId"`
	Base   *int64          `json:"base"`
	Source snapshot.Bundle `json:"source"`
}

// publishSnapshot returns the previous receipt when the same working copy retries a committed upload.
func (s *service) publishSnapshot(ctx context.Context, who account, p projectInfo, input publishInput) (publicationResult, bool, error) {
	if input.Base == nil || *input.Base < 0 || len(input.CopyID) != 26 {
		return publicationResult{}, false, errInvalid
	}

	source, err := json.Marshal(input.Source)
	if err != nil {
		return publicationResult{}, false, err
	}
	prefix := fmt.Sprintf("projects/%s/%x/", p.ID, sha256.Sum256(append(source, input.CopyID...)))
	// A retry after a lost success response may acknowledge the same author's publication.
	if p.Revision != *input.Base {
		if p.Revision == *input.Base+1 && strings.HasPrefix(p.key, prefix) && p.lastPublishedByUser {
			return publicationResult{p.Revision, *p.PublishedAt}, true, nil
		}
		return publicationResult{}, false, errConflict
	}
	doc, err := input.Source.Render(ctx)
	if err != nil {
		return publicationResult{}, false, fail(422, "文档校验失败：{detail}", map[string]any{"detail": err.Error()})
	}
	data, err := json.Marshal(publication{input.Source, doc})
	if err != nil {
		return publicationResult{}, false, err
	}
	if len(data) > objectLimit {
		return publicationResult{}, false, fail(413, "文档超过大小限制", nil)
	}
	key := fmt.Sprintf("%s%x.json", prefix, sha256.Sum256(data))
	if err = s.objects.put(ctx, key, data); err != nil {
		return publicationResult{}, false, err
	}
	result, err := s.store.commit(ctx, who.ID, p.ID, key, *input.Base)
	if err != nil {
		return publicationResult{}, false, err
	}
	return result, false, nil
}
