package cloud

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"path"
	"strings"

	"github.com/apicat/apicat/v3/internal/model"
	"github.com/apicat/apicat/v3/internal/snapshot"
	"github.com/labstack/echo/v5"
)

// A source response always pairs one immutable object with its recorded revision.
func (s *service) source(c *echo.Context) error {
	p, err := s.documentProject(c)
	if err != nil {
		return err
	}
	data, err := s.objects.get(c.Request().Context(), p.key)
	if err != nil {
		return err
	}
	var stored struct{ Source json.RawMessage }
	if err := json.Unmarshal(data, &stored); err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"revision": p.Revision, "source": stored.Source})
}

// The virtual entry name stays stable when a project switches between YAML and JSON.
// Relative references resolve alongside it, within the current publication only.
func (s *service) rawFile(c *echo.Context) error {
	if c.QueryParams().Has("revision") {
		return errInvalid
	}
	p, err := s.documentProject(c)
	if err != nil {
		return err
	}
	data, err := s.objects.get(c.Request().Context(), p.key)
	if err != nil {
		return err
	}
	var stored struct{ Source snapshot.Bundle }
	if err := json.Unmarshal(data, &stored); err != nil {
		return err
	}
	name := strings.TrimPrefix(c.Request().URL.Path, "/api/cloud/projects/"+p.ID+"/raw/")
	if name == "openapi" {
		name = stored.Source.Entry
	}
	file, ok := stored.Source.Files[name]
	if !ok {
		return fail(404, "文档文件不存在", nil)
	}
	media := "application/yaml"
	if strings.EqualFold(path.Ext(name), ".json") {
		media = "application/json"
	}
	c.Response().Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	return c.Blob(200, media, []byte(file))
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
	key := prefix + snapshotObjectName(data)
	if err = s.objects.put(ctx, key, data); err != nil {
		return publicationResult{}, false, err
	}
	result, err := s.store.commit(ctx, who.ID, p.ID, key, *input.Base, nil)
	if err != nil {
		return publicationResult{}, false, err
	}
	return result, false, nil
}

func snapshotObjectName(data []byte) string {
	return fmt.Sprintf("%x.json", sha256.Sum256(data))
}

// Restore references the immutable snapshot and records the acting member.
// Check the object outside the transaction. The final conditional update
// checks publishing permission and the very same head the member reviewed.
func (s *service) restoreRevision(ctx context.Context, who account, p projectInfo, target, base int64) (publicationResult, error) {
	if !p.CanPublish {
		return publicationResult{}, fail(403, "需要项目发布权限", nil)
	}
	if base < 1 || target < 1 {
		return publicationResult{}, errInvalid
	}
	if p.Revision != base {
		return publicationResult{}, errConflict
	}
	if target >= base {
		return publicationResult{}, errInvalid
	}
	old, err := s.store.memberRevision(ctx, who.ID, p.ID, target)
	if err != nil {
		return publicationResult{}, err
	}
	data, err := s.objects.get(ctx, old.key)
	if err != nil {
		return publicationResult{}, fmt.Errorf("read snapshot for revision %d: %w", target, err)
	}
	if path.Base(old.key) != snapshotObjectName(data) {
		return publicationResult{}, fmt.Errorf("snapshot checksum mismatch for revision %d", target)
	}
	return s.store.commit(ctx, who.ID, p.ID, old.key, base, &target)
}
