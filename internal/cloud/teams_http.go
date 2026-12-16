package cloud

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

func (s *service) teams(c *echo.Context) error {
	ctx := c.Request().Context()
	user, err := s.store.identity(ctx, tokenFor(c))
	if err != nil {
		return err
	}
	if c.Request().Method == http.MethodGet {
		teams, err := s.store.teams(ctx, user.ID)
		if err != nil {
			return err
		}
		return c.JSON(200, teams)
	}
	var input struct{ Name string }
	if err := decode(c, &input, 2048); err != nil {
		return err
	}
	team, err := s.store.createTeam(ctx, user.ID, input.Name)
	if err != nil {
		return err
	}
	return c.JSON(201, team)
}

func (s *service) team(c *echo.Context) error {
	ctx := c.Request().Context()
	user, err := s.store.identity(ctx, tokenFor(c))
	if err != nil {
		return err
	}
	team, err := s.store.team(ctx, user.ID, c.Param("team"))
	if err != nil {
		return err
	}
	projects, err := s.store.teamProjects(ctx, user.ID, team.ID)
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"team": team, "projects": projects})
}

func (s *service) moveProject(c *echo.Context) error {
	a, p, err := s.access(c)
	if err != nil {
		return err
	}
	if !p.CanMove {
		return fail(403, "只有当前工作区的负责人可以转移项目", nil)
	}
	var input struct {
		ExpectedTeamID *string `json:"expectedTeamId"`
		TeamID         string  `json:"teamId"`
	}
	if err := decode(c, &input, 2048); err != nil {
		return err
	}
	if err := s.store.moveProject(c.Request().Context(), a.ID, p.ID, input.ExpectedTeamID, input.TeamID); err != nil {
		return err
	}
	return c.JSON(200, map[string]string{"teamId": input.TeamID})
}

func (s *service) ownership(c *echo.Context) error {
	ctx := c.Request().Context()
	a, err := s.store.identity(ctx, tokenFor(c))
	if err != nil {
		return err
	}
	team, err := s.store.team(ctx, a.ID, c.Param("team"))
	if err != nil {
		return err
	}
	if !team.Owner {
		return fail(403, "需要团队负责人权限", nil)
	}
	project := c.Param("id")
	if !projectID.MatchString(project) {
		return errDenied
	}
	if c.Request().Method == http.MethodGet {
		result, err := s.store.projectOwnership(ctx, team.ID, project, a.ID)
		if err != nil {
			return err
		}
		return c.JSON(200, result)
	}
	var input struct {
		ExpectedOwnerID string `json:"expectedOwnerId"`
		NewOwnerID      string `json:"newOwnerId"`
	}
	if err := decode(c, &input, 2048); err != nil {
		return err
	}
	if err := s.store.transferProject(ctx, team.ID, project, a.ID, input.ExpectedOwnerID, input.NewOwnerID); err != nil {
		return err
	}
	return c.JSON(200, map[string]string{"ownerId": input.NewOwnerID})
}
