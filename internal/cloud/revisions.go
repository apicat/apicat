package cloud

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type revisionInfo struct {
	Revision     int64     `json:"revision"`
	Author       string    `json:"author"`
	PublishedAt  time.Time `json:"publishedAt"`
	RestoredFrom *int64    `json:"restoredFrom,omitempty"`
	key          string
}

const memberRevisions = `SELECT r.revision,u.email,r.published_at,r.restored_from,r.object_key
 FROM cloud_revisions r JOIN cloud_users u ON u.id=r.author_id
 JOIN cloud_members m ON m.project_id=r.project_id WHERE m.user_id=$1 AND r.project_id=$2`

func scanRevision(row pgx.Row) (revisionInfo, error) {
	var r revisionInfo
	err := row.Scan(&r.Revision, &r.Author, &r.PublishedAt, &r.RestoredFrom, &r.key)
	return r, err
}

func (s *Store) memberRevision(ctx context.Context, user, project string, revision int64) (revisionInfo, error) {
	r, err := scanRevision(s.pool.QueryRow(ctx, memberRevisions+" AND r.revision=$3", user, project, revision))
	if errors.Is(err, pgx.ErrNoRows) {
		return r, errDenied
	}
	return r, err
}

type revisionPage struct {
	Project    projectInfo    `json:"project"`
	Revisions  []revisionInfo `json:"revisions"`
	NextBefore int64          `json:"nextBefore,omitempty"`
}

const revisionsPerPage = 30

func (s *Store) revisionHistory(ctx context.Context, user string, p projectInfo, before int64) (revisionPage, error) {
	page := revisionPage{Project: p}
	if !p.CanReadHistory {
		return page, errDenied
	}
	rows, err := s.pool.Query(ctx, memberRevisions+` AND r.revision<=$3 AND ($4::bigint=0 OR r.revision<$4)
 ORDER BY r.revision DESC LIMIT $5`, user, p.ID, p.Revision, before, revisionsPerPage+1)
	if err != nil {
		return page, err
	}
	page.Revisions, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (revisionInfo, error) { return scanRevision(row) })
	if err != nil {
		return page, err
	}
	if len(page.Revisions) > revisionsPerPage {
		page.Revisions = page.Revisions[:revisionsPerPage]
		page.NextBefore = page.Revisions[revisionsPerPage-1].Revision
	}
	return page, nil
}
