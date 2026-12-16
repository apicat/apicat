package cloud

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

type projectOwnership struct {
	Owner      account   `json:"owner"`
	Candidates []account `json:"candidates"`
}

// Scope the project to the team and its owner before returning any account details.
const ownedTeamProject = ` FROM cloud_projects p JOIN cloud_workspaces w ON w.id=p.workspace_id
 WHERE w.id=$1 AND p.id=$2 AND w.kind='team' AND w.owner_id=$3`

func (s *Store) projectOwnership(ctx context.Context, team, project, actor string) (projectOwnership, error) {
	var result projectOwnership
	err := s.pool.QueryRow(ctx, "SELECT p.owner_id,(SELECT email FROM cloud_users WHERE id=p.owner_id)"+ownedTeamProject, team, project, actor).Scan(&result.Owner.ID, &result.Owner.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, errDenied
	}
	if err != nil {
		return result, err
	}
	rows, err := s.pool.Query(ctx, `SELECT u.id,u.email FROM cloud_team_members tm JOIN cloud_users u ON u.id=tm.user_id
 WHERE tm.team_id=$1 AND u.id<>$2 ORDER BY u.email,u.id`, team, result.Owner.ID)
	if err != nil {
		return result, err
	}
	result.Candidates, err = pgx.CollectRows(rows, pgx.RowToStructByPos[account])
	return result, err
}

func (s *Store) transferProject(ctx context.Context, team, project, actor, expected, next string) error {
	if !projectID.MatchString(expected) || !projectID.MatchString(next) {
		return errInvalid
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := lockWorkspace(ctx, tx, &team, nil); err != nil {
			return err
		}
		var current string
		err := tx.QueryRow(ctx, "SELECT p.owner_id"+ownedTeamProject+" FOR NO KEY UPDATE OF p", team, project, actor).Scan(&current)
		if errors.Is(err, pgx.ErrNoRows) {
			return errDenied
		}
		if err != nil {
			return err
		}
		if current == next {
			return nil
		}
		if current != expected {
			return fail(409, "项目负责人已变更，请重新确认移交", nil)
		}

		// A team member can take ownership while their project invitation is pending.
		_, err = tx.Exec(ctx, `DELETE FROM cloud_invitations WHERE project_id=$1
 AND email=(SELECT email FROM cloud_users WHERE id=$2) AND accepted_at IS NULL`, project, next)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO cloud_members(project_id,user_id,can_publish)
 SELECT $1,user_id,true FROM cloud_team_members WHERE team_id=$2 AND user_id=$3
 ON CONFLICT(project_id,user_id) DO UPDATE SET can_publish=true`, project, team, next)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fail(400, "接任者必须是当前团队成员", nil)
		}
		_, err = tx.Exec(ctx, "UPDATE cloud_projects SET owner_id=$2 WHERE id=$1", project, next)
		return err
	})
}
