package cloud

import (
	"errors"
	"strconv"

	"github.com/labstack/echo/v5"
)

func positiveRevision(raw string) (int64, error) {
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 1 {
		return 0, errInvalid
	}
	return n, nil
}

// Select both metadata and object key from the requested revision.
func (s *service) documentProject(c *echo.Context) (projectInfo, error) {
	pinned := c.QueryParams().Has("revision")
	who, p, err := s.projectAccess(c, !pinned)
	if err != nil {
		return p, err
	}
	if p.Revision == 0 {
		return p, fail(404, "项目尚未发布文档", nil)
	}
	if pinned {
		n, err := positiveRevision(c.QueryParam("revision"))
		if err != nil {
			return p, err
		}
		r, err := s.store.memberRevision(c.Request().Context(), who.ID, p.ID, n)
		if err != nil {
			return p, err
		}
		p.Revision, p.PublishedAt, p.key = r.Revision, &r.PublishedAt, r.key
	}
	return p, nil
}

func (s *service) revisions(c *echo.Context) error {
	who, p, err := s.access(c)
	if err != nil {
		return err
	}
	var before int64
	if c.QueryParams().Has("before") {
		before, err = positiveRevision(c.QueryParam("before"))
		if err != nil {
			return err
		}
	}
	page, err := s.store.revisionHistory(c.Request().Context(), who.ID, p, before)
	if err != nil {
		return err
	}
	return c.JSON(200, page)
}

func (s *service) restore(c *echo.Context) error {
	who, p, err := s.access(c)
	if err != nil {
		return err
	}
	target, err := positiveRevision(c.Param("revision"))
	if err != nil {
		return err
	}
	var input struct {
		Base int64 `json:"base"`
	}
	if err := decode(c, &input, 2048); err != nil {
		return err
	}
	result, err := s.restoreRevision(c.Request().Context(), who, p, target, input.Base)
	if errors.Is(err, errConflict) {
		return fail(409, "版本已变更，请核对最新记录后再确认恢复", nil)
	}
	if err != nil {
		return err
	}
	return c.JSON(201, result)
}
