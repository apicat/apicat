package cloud

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var errInvitation = errors.New("invitation unavailable for this account")

type member struct {
	account
	CanPublish bool `json:"canPublish"`
	Owner      bool `json:"owner"`
}
type pendingInvitation struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	ExpiresAt time.Time `json:"expiresAt"`
}
type membershipList struct {
	Members     []member            `json:"members"`
	Invitations []pendingInvitation `json:"invitations"`
}

// Exactly one ID identifies an invitation's destination.
type invitationTarget struct {
	ProjectID *string `json:"projectId,omitempty"`
	TeamID    *string `json:"teamId,omitempty"`
}

func (s *Store) members(ctx context.Context, target invitationTarget) (membershipList, error) {
	var out membershipList
	id := target.ProjectID
	query := `SELECT u.id,u.email,m.can_publish,p.owner_id=u.id FROM cloud_members m
 JOIN cloud_users u ON u.id=m.user_id JOIN cloud_projects p ON p.id=m.project_id
 WHERE m.project_id=$1 ORDER BY p.owner_id=u.id DESC,u.email`
	if target.TeamID != nil {
		id = target.TeamID
		query = `SELECT u.id,u.email,false,w.owner_id=u.id FROM cloud_team_members m
 JOIN cloud_users u ON u.id=m.user_id JOIN cloud_workspaces w ON w.id=m.team_id
 WHERE m.team_id=$1 ORDER BY w.owner_id=u.id DESC,u.email`
	}
	rows, err := s.pool.Query(ctx, query, id)
	if err != nil {
		return out, err
	}
	out.Members, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (member, error) {
		var m member
		err := r.Scan(&m.ID, &m.Email, &m.CanPublish, &m.Owner)
		return m, err
	})
	if err != nil {
		return out, err
	}
	rows, err = s.pool.Query(ctx, `SELECT id,email,expires_at FROM cloud_invitations
 WHERE (project_id=$1 OR team_id=$2) AND accepted_at IS NULL AND expires_at>now() ORDER BY email`, target.ProjectID, target.TeamID)
	if err != nil {
		return out, err
	}
	out.Invitations, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (pendingInvitation, error) {
		var i pendingInvitation
		err := r.Scan(&i.ID, &i.Email, &i.ExpiresAt)
		return i, err
	})
	return out, err
}

// An old owner's in-flight membership edit must either commit before a
// handover or fail its authorization check after the new owner takes over.
func (s *Store) changeRoster(ctx context.Context, actor string, target invitationTarget, change func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		workspace, err := lockWorkspace(ctx, tx, target.TeamID, target.ProjectID)
		if err != nil {
			return err
		}
		var current bool
		denied := "需要项目管理权限"
		if target.TeamID != nil {
			denied = "需要团队负责人权限"
			err = tx.QueryRow(ctx, "SELECT true FROM cloud_workspaces WHERE id=$1 AND owner_id=$2 AND kind='team'", workspace, actor).Scan(&current)
		} else {
			err = tx.QueryRow(ctx, "SELECT workspace_id=$3 FROM cloud_projects WHERE id=$1 AND owner_id=$2 FOR SHARE", target.ProjectID, actor, workspace).Scan(&current)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return fail(403, denied, nil)
		}
		if err != nil {
			return err
		}
		if !current {
			return fail(409, "项目所属工作区已变更，请刷新后重试", nil)
		}
		return change(tx)
	})
}

func (s *Store) invite(ctx context.Context, actor string, target invitationTarget, email string) (string, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return "", err
	}
	token := rand.Text()
	digest := sha256.Sum256([]byte(token))
	id := target.ProjectID
	duplicateKey := "该用户已是项目成员"
	query := `INSERT INTO cloud_invitations(project_id,email,digest,expires_at)
 SELECT $1,$2,$3,now()+interval '7 days'
 WHERE NOT EXISTS(SELECT 1 FROM cloud_members m JOIN cloud_users u ON u.id=m.user_id WHERE m.project_id=$1 AND u.email=$2)
 ON CONFLICT(project_id,email) DO UPDATE SET digest=excluded.digest,expires_at=excluded.expires_at,accepted_at=NULL`
	if target.TeamID != nil {
		id, duplicateKey = target.TeamID, "该用户已是团队成员"
		query = `INSERT INTO cloud_invitations(team_id,email,digest,expires_at)
 SELECT $1,$2,$3,now()+interval '7 days'
 WHERE NOT EXISTS(SELECT 1 FROM cloud_team_members m JOIN cloud_users u ON u.id=m.user_id WHERE m.team_id=$1 AND u.email=$2)
 ON CONFLICT(team_id,email) DO UPDATE SET digest=excluded.digest,expires_at=excluded.expires_at,accepted_at=NULL`
	}
	err = s.changeRoster(ctx, actor, target, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, query, id, email, digest[:])
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fail(409, duplicateKey, nil)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return token, nil
}
func (s *Store) accept(ctx context.Context, user account, token string) (invitationTarget, error) {
	digest := sha256.Sum256([]byte(token))
	var target invitationTarget
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var accepted bool
		err := tx.QueryRow(ctx, `SELECT project_id,team_id,accepted_at IS NOT NULL FROM cloud_invitations WHERE digest=$1 AND email=$2 AND expires_at>now() FOR UPDATE`, digest[:], user.Email).Scan(&target.ProjectID, &target.TeamID, &accepted)
		if errors.Is(err, pgx.ErrNoRows) {
			return errInvitation
		}
		if err != nil {
			return err
		}
		// An acknowledged invite remains retryable until expiry or removal. Removal
		// deletes its receipt in the same transaction as the membership.
		if accepted {
			return nil
		}
		id := target.ProjectID
		insert := "INSERT INTO cloud_members(project_id,user_id) VALUES($1,$2) ON CONFLICT DO NOTHING"
		if target.TeamID != nil {
			id = target.TeamID
			insert = "INSERT INTO cloud_team_members(team_id,user_id) VALUES($1,$2) ON CONFLICT DO NOTHING"
		}
		if _, err = tx.Exec(ctx, insert, id, user.ID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE cloud_invitations SET accepted_at=now() WHERE digest=$1", digest[:])
		return err
	})
	return target, err
}
func (s *Store) removeMember(ctx context.Context, actor, project, user string) error {
	return s.changeRoster(ctx, actor, invitationTarget{ProjectID: &project}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "DELETE FROM cloud_invitations WHERE project_id=$1 AND email=(SELECT email FROM cloud_users WHERE id=$2)", project, user); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, "DELETE FROM cloud_members WHERE project_id=$1 AND user_id=$2 AND user_id<>(SELECT owner_id FROM cloud_projects WHERE id=$1)", project, user)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errInvalid
		}
		return nil
	})
}
func (s *Store) setPublish(ctx context.Context, actor, project, user string, allow bool) error {
	return s.changeRoster(ctx, actor, invitationTarget{ProjectID: &project}, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "UPDATE cloud_members SET can_publish=$3 WHERE project_id=$1 AND user_id=$2 AND user_id<>(SELECT owner_id FROM cloud_projects WHERE id=$1)", project, user, allow)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errInvalid
		}
		return nil
	})
}

type invitationPreview struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

func (s *Store) invitationPreview(ctx context.Context, user account, token string) (invitationPreview, error) {
	digest := sha256.Sum256([]byte(token))
	var preview invitationPreview
	err := s.pool.QueryRow(ctx, `SELECT coalesce(p.name,w.name), CASE WHEN i.team_id IS NULL THEN 'project' ELSE 'team' END
 FROM cloud_invitations i LEFT JOIN cloud_projects p ON p.id=i.project_id LEFT JOIN cloud_workspaces w ON w.id=i.team_id
 WHERE i.digest=$1 AND i.email=$2 AND i.expires_at>now()`, digest[:], user.Email).Scan(&preview.Name, &preview.Kind)
	if errors.Is(err, pgx.ErrNoRows) {
		err = errInvitation
	}
	return preview, err
}

func (s *Store) revokeInvitation(ctx context.Context, actor string, target invitationTarget, invitation string) error {
	return s.changeRoster(ctx, actor, target, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "DELETE FROM cloud_invitations WHERE id=$1 AND (project_id=$2 OR team_id=$3) AND accepted_at IS NULL", invitation, target.ProjectID, target.TeamID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errInvitation
		}
		return nil
	})
}
