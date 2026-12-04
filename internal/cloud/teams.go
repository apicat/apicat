package cloud

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

var errTeamDenied = errors.New("team not accessible")

// Membership changes, project creation, ownership transfers and final publication
// commits share the workspace row. Removing a team member takes an exclusive
// NO KEY UPDATE lock so these operations check the grants after any removal.
// Document reads and object storage operations do not take this lock.
func lockTeamAccess(ctx context.Context, tx pgx.Tx, teamID, projectID *string) error {
	_, err := tx.Exec(ctx, `SELECT id FROM cloud_workspaces WHERE kind='team'
 AND id=coalesce($1::uuid,(SELECT workspace_id FROM cloud_projects WHERE id=$2)) FOR SHARE`, teamID, projectID)
	return err
}

func (s *Store) removeTeamMember(ctx context.Context, actor, team, user string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var owner string
		err := tx.QueryRow(ctx, `SELECT owner_id FROM cloud_workspaces WHERE id=$1 AND kind='team' AND owner_id=$2
 FOR NO KEY UPDATE`, team, actor).Scan(&owner)
		if errors.Is(err, pgx.ErrNoRows) {
			return fail(403, "需要团队负责人权限", nil)
		}
		if err != nil {
			return err
		}
		if user == owner {
			return fail(400, "无法移除团队负责人", nil)
		}
		var email string
		err = tx.QueryRow(ctx, `SELECT u.email FROM cloud_team_members tm JOIN cloud_users u ON u.id=tm.user_id
 WHERE tm.team_id=$1 AND tm.user_id=$2`, team, user).Scan(&email)
		if errors.Is(err, pgx.ErrNoRows) {
			// A repeated removal must also leave a separately invited project guest alone.
			return nil
		}
		if err != nil {
			return err
		}

		// An acceptance locks its invitation before adding membership. Delete the
		// invitations first so a concurrent acceptance finishes before grant cleanup.
		if _, err = tx.Exec(ctx, `DELETE FROM cloud_invitations WHERE email=$2 AND
 (team_id=$1 OR project_id IN (SELECT id FROM cloud_projects WHERE workspace_id=$1))`, team, email); err != nil {
			return err
		}
		// The succeeding owner may already have an outstanding project invitation.
		if _, err = tx.Exec(ctx, `DELETE FROM cloud_invitations WHERE accepted_at IS NULL
 AND email=(SELECT email FROM cloud_users WHERE id=$3)
 AND project_id IN (SELECT id FROM cloud_projects WHERE workspace_id=$1 AND owner_id=$2)`, team, user, owner); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `WITH transferred AS (
 UPDATE cloud_projects SET owner_id=$3 WHERE workspace_id=$1 AND owner_id=$2 RETURNING id
 ) INSERT INTO cloud_members(project_id,user_id,can_publish)
 SELECT id,$3,true FROM transferred ON CONFLICT(project_id,user_id) DO UPDATE SET can_publish=true`, team, user, owner); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `DELETE FROM cloud_members m USING cloud_projects p
 WHERE m.project_id=p.id AND p.workspace_id=$1 AND m.user_id=$2`, team, user); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "DELETE FROM cloud_team_members WHERE team_id=$1 AND user_id=$2", team, user)
		return err
	})
}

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
