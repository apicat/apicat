package cloud

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

func (s *service) managedProject(c *echo.Context) (projectInfo, error) {
	_, p, err := s.access(c)
	if err != nil {
		return p, err
	}
	if !p.CanManage {
		return p, fail(403, "需要项目管理权限", nil)
	}
	return p, nil
}
func (s *service) managedTarget(c *echo.Context) (invitationTarget, error) {
	if id := c.Param("team"); id != "" {
		ctx := c.Request().Context()
		a, err := s.store.identity(ctx, tokenFor(c))
		if err != nil {
			return invitationTarget{}, err
		}
		team, err := s.store.team(ctx, a.ID, id)
		if err != nil {
			return invitationTarget{}, err
		}
		if !team.Owner {
			return invitationTarget{}, fail(403, "需要团队负责人权限", nil)
		}
		return invitationTarget{TeamID: &team.ID}, nil
	}
	p, err := s.managedProject(c)
	if err != nil {
		return invitationTarget{}, err
	}
	return invitationTarget{ProjectID: &p.ID}, nil
}

func (s *service) members(c *echo.Context) error {
	target, err := s.managedTarget(c)
	if err != nil {
		return err
	}
	result, err := s.store.members(c.Request().Context(), target)
	if err != nil {
		return err
	}
	return c.JSON(200, result)
}
func (s *service) invite(c *echo.Context) error {
	target, err := s.managedTarget(c)
	if err != nil {
		return err
	}
	var input struct{ Email string }
	if err := decode(c, &input, 2048); err != nil {
		return err
	}
	token, err := s.store.invite(c.Request().Context(), target, input.Email)
	if err != nil {
		return err
	}
	return c.JSON(201, map[string]string{"path": "/invite#" + token})
}
func (s *service) invitation(c *echo.Context) error {
	ctx := c.Request().Context()
	a, err := s.store.identity(ctx, tokenFor(c))
	if err != nil {
		return err
	}
	var input struct{ Invitation string }
	if err := decode(c, &input, 2048); err != nil {
		return err
	}
	if c.Path() == "/api/cloud/invitations/preview" {
		preview, err := s.store.invitationPreview(ctx, a, input.Invitation)
		if err != nil {
			return err
		}
		return c.JSON(200, preview)
	}
	target, err := s.store.accept(ctx, a, input.Invitation)
	if err != nil {
		return err
	}
	return c.JSON(200, target)
}
func (s *service) changeMember(c *echo.Context) error {
	p, err := s.managedProject(c)
	if err != nil {
		return err
	}
	user := c.Param("user")
	if !projectID.MatchString(user) {
		return errInvalid
	}
	ctx := c.Request().Context()
	if c.Request().Method == http.MethodDelete {
		err = s.store.removeMember(ctx, p.ID, user)
	} else {
		var input struct {
			CanPublish *bool `json:"canPublish"`
		}
		if err := decode(c, &input, 2048); err != nil {
			return err
		}
		if input.CanPublish == nil {
			return errInvalid
		}
		err = s.store.setPublish(ctx, p.ID, user, *input.CanPublish)
	}
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]bool{"ok": true})
}
func (s *service) revokeInvitation(c *echo.Context) error {
	target, err := s.managedTarget(c)
	if err != nil {
		return err
	}
	id := c.Param("invite")
	if !projectID.MatchString(id) {
		return errInvalid
	}
	if err := s.store.revokeInvitation(c.Request().Context(), target, id); err != nil {
		return err
	}
	return c.JSON(200, map[string]bool{"ok": true})
}
