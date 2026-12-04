package cloud

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

var errTeamDenied = errors.New("team not accessible")

type teamInfo struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Owner bool   `json:"owner"`
}

func (s *Store) createTeam(ctx context.Context, user, name string) (teamInfo, error) {
	team := teamInfo{Name: strings.TrimSpace(name), Owner: true}
	if team.Name == "" || len(team.Name) > 180 {
		return team, errInvalid
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "INSERT INTO cloud_workspaces(owner_id,name,kind) VALUES($1,$2,'team') RETURNING id", user, team.Name).Scan(&team.ID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO cloud_team_members(team_id,user_id) VALUES($1,$2)", team.ID, user)
		return err
	})
	return team, err
}

const joinedTeams = `SELECT w.id,w.name,w.owner_id=$1 FROM cloud_workspaces w
 JOIN cloud_team_members m ON m.team_id=w.id WHERE m.user_id=$1 AND w.kind='team'`

func (s *Store) teams(ctx context.Context, user string) ([]teamInfo, error) {
	rows, err := s.pool.Query(ctx, joinedTeams+" ORDER BY w.name,w.id", user)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[teamInfo])
}
func (s *Store) team(ctx context.Context, user, id string) (teamInfo, error) {
	var team teamInfo
	if !projectID.MatchString(id) {
		return team, errTeamDenied
	}
	err := s.pool.QueryRow(ctx, joinedTeams+" AND w.id=$2", user, id).Scan(&team.ID, &team.Name, &team.Owner)
	if errors.Is(err, pgx.ErrNoRows) {
		err = errTeamDenied
	}
	return team, err
}

func (s *Store) teamProjects(ctx context.Context, user, team string) ([]projectInfo, error) {
	rows, err := s.pool.Query(ctx, projectSelect+` WHERE w.id=$2 AND tm.user_id IS NOT NULL
 AND (`+workspaceAccess+` OR p.visibility='public') ORDER BY p.name,p.id`, user, team)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (projectInfo, error) { return scanProject(r) })
}
