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
