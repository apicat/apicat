package cloud

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

//go:embed schema.sql
var schema string

var (
	errInvalid  = errors.New("invalid input")
	errLogin    = errors.New("authentication required")
	errDenied   = errors.New("project not accessible")
	errConflict = errors.New("revision conflict")
	errExists   = errors.New("already exists")
)

type Store struct{ pool *pgxpool.Pool }

func Open(ctx context.Context, dsn string) (*Store, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err = applySchema(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool}, nil
}

// Record an applied schema in the same transaction as its DDL. Restarts then
// avoid taking table locks on memberships and invitations used by live requests.
func applySchema(ctx context.Context, pool *pgxpool.Pool) error {
	digest := sha256.Sum256([]byte(schema))
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// Concurrent first starts must serialize creation of the migration table itself.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('apicat.cloud.schema')::bigint)"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS cloud_applied_schemas (digest bytea PRIMARY KEY)"); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, "INSERT INTO cloud_applied_schemas(digest) VALUES($1) ON CONFLICT DO NOTHING", digest[:])
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		_, err = tx.Exec(ctx, schema)
		return err
	})
}

func (s *Store) Close() { s.pool.Close() }

type account struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}
type projectInfo struct {
	ID                  string     `json:"id"`
	Name                string     `json:"name"`
	TeamID              *string    `json:"teamId,omitempty"`
	TeamName            *string    `json:"teamName,omitempty"`
	Visibility          string     `json:"visibility"`
	Revision            int64      `json:"revision"`
	CanReadHistory      bool       `json:"canReadHistory"`
	CanManage           bool       `json:"canManage"`
	CanMove             bool       `json:"canMove"`
	CanPublish          bool       `json:"canPublish"`
	PublishedAt         *time.Time `json:"publishedAt,omitempty"`
	lastPublishedByUser bool
	key                 string
}

func uniqueError(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return errExists
	}
	return err
}
func normalizeEmail(value string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(value))
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 254 {
		return "", errInvalid
	}
	return email, nil
}
func validPassword(password string) bool {
	return len(password) <= 72 && utf8.RuneCountInString(password) >= 10
}

func (s *Store) register(ctx context.Context, email, password, invite string) error {
	email, err := normalizeEmail(email)
	if err != nil || !validPassword(password) {
		return errInvalid
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if invite != "" {
			digest := sha256.Sum256([]byte(invite))
			var valid bool
			err := tx.QueryRow(ctx, "SELECT true FROM cloud_invitations WHERE digest=$1 AND email=$2 AND accepted_at IS NULL AND expires_at>now() FOR SHARE", digest[:], email).Scan(&valid)
			if errors.Is(err, pgx.ErrNoRows) {
				return errInvitation
			}
			if err != nil {
				return err
			}
		}
		var id string
		if err := tx.QueryRow(ctx, "INSERT INTO cloud_users(email,password_hash) VALUES($1,$2) RETURNING id", email, hash).Scan(&id); err != nil {
			return uniqueError(err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO cloud_workspaces(owner_id,name) VALUES($1,$2)", id, email); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO cloud_instance_admin(user_id) VALUES($1) ON CONFLICT DO NOTHING", id)
		return err
	})
}

const sessionTTL = 7 * 24 * time.Hour

func newSessionToken() (string, [32]byte, error) {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", [32]byte{}, err
	}
	token := hex.EncodeToString(buf[:])
	return token, sha256.Sum256([]byte(token)), nil
}

func (s *Store) login(ctx context.Context, email, password string) (string, error) {
	var id string
	var hash []byte
	err := s.pool.QueryRow(ctx, "SELECT id,password_hash FROM cloud_users WHERE email=$1", strings.ToLower(strings.TrimSpace(email))).Scan(&id, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errLogin
	}
	if err != nil {
		return "", err
	}
	if len(password) > 72 || bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil {
		return "", errLogin
	}
	return s.startSession(ctx, id, hash)
}

// Serialize only the insert with password changes. If the password changed
// during bcrypt verification, the old hash must never grant a new session.
func (s *Store) startSession(ctx context.Context, id string, verifiedHash []byte) (string, error) {
	token, digest, err := newSessionToken()
	if err != nil {
		return "", err
	}
	tag, err := s.pool.Exec(ctx, `INSERT INTO cloud_sessions(digest,user_id,expires_at)
 SELECT $1,id,$2 FROM cloud_users WHERE id=$3 AND password_hash=$4 FOR SHARE`, digest[:], time.Now().Add(sessionTTL), id, verifiedHash)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", errLogin
	}
	return token, nil
}

const activeSession = ` FROM cloud_sessions s JOIN cloud_users u ON u.id=s.user_id
 WHERE s.digest=$1 AND s.expires_at>now()`

func (s *Store) identity(ctx context.Context, token string) (account, error) {
	var a account
	if len(token) != 64 {
		return a, errLogin
	}
	digest := sha256.Sum256([]byte(token))
	err := s.pool.QueryRow(ctx, "SELECT u.id,u.email"+activeSession, digest[:]).Scan(&a.ID, &a.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		err = errLogin
	}
	return a, err
}

func (s *Store) changePassword(ctx context.Context, token, current, next string) (string, error) {
	if len(token) != 64 {
		return "", errLogin
	}
	digest := sha256.Sum256([]byte(token))
	var id string
	var hash []byte
	err := s.pool.QueryRow(ctx, "SELECT u.id,u.password_hash"+activeSession, digest[:]).Scan(&id, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errLogin
	}
	if err != nil {
		return "", err
	}
	if !validPassword(next) {
		return "", fail(400, "密码至少 10 个字符，最多 72 字节。", nil)
	}
	if len(current) > 72 || bcrypt.CompareHashAndPassword(hash, []byte(current)) != nil {
		return "", fail(403, "当前密码不正确", nil)
	}
	if current == next {
		return "", fail(400, "新密码不能与当前密码相同", nil)
	}
	nextHash, err := bcrypt.GenerateFromPassword([]byte(next), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	newToken, newDigest, err := newSessionToken()
	if err != nil {
		return "", err
	}
	// Recheck both the verified hash and session after bcrypt. Rotate this
	// session and revoke all others in the same transaction as the change.
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "UPDATE cloud_users SET password_hash=$3 WHERE id=$1 AND password_hash=$2", id, hash, nextHash)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errLogin
		}
		tag, err = tx.Exec(ctx, `UPDATE cloud_sessions SET digest=$3,expires_at=$4
 WHERE user_id=$1 AND digest=$2 AND expires_at>now()`, id, digest[:], newDigest[:], time.Now().Add(sessionTTL))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errLogin
		}
		_, err = tx.Exec(ctx, "DELETE FROM cloud_sessions WHERE user_id=$1 AND digest<>$2", id, newDigest[:])
		return err
	})
	if err != nil {
		return "", err
	}
	return newToken, nil
}

func validVisibility(value string) bool {
	return value == "private" || value == "public"
}

func (s *Store) create(ctx context.Context, user, name, visibility string, teamID *string) (projectInfo, error) {
	if visibility == "" {
		visibility = "private"
	}
	p := projectInfo{TeamID: teamID, Name: strings.TrimSpace(name), Visibility: visibility, CanPublish: true, CanManage: true, CanReadHistory: true}
	if p.Name == "" || len(p.Name) > 180 || !validVisibility(visibility) || (teamID != nil && !projectID.MatchString(*teamID)) {
		return p, errInvalid
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if teamID != nil {
			if _, err := lockWorkspace(ctx, tx, teamID, nil); err != nil {
				return err
			}
		}
		err := tx.QueryRow(ctx, `INSERT INTO cloud_projects(workspace_id,name,owner_id,visibility)
 SELECT w.id,$2,$1,$3 FROM cloud_workspaces w
 WHERE ($4::uuid IS NULL AND w.kind='personal' AND w.owner_id=$1)
 OR (w.id=$4 AND w.kind='team' AND EXISTS (SELECT 1 FROM cloud_team_members m WHERE m.team_id=w.id AND m.user_id=$1))
 RETURNING id,(SELECT owner_id=$1 FROM cloud_workspaces WHERE id=workspace_id)`, user, p.Name, visibility, teamID).Scan(&p.ID, &p.CanMove)
		if errors.Is(err, pgx.ErrNoRows) {
			return errTeamDenied
		}
		if err != nil {
			return uniqueError(err)
		}
		_, err = tx.Exec(ctx, "INSERT INTO cloud_members(project_id,user_id,can_publish) VALUES($1,$2,true)", p.ID, user)
		return err
	})
	return p, err
}

const projectSelect = `SELECT p.id,p.name,tm.team_id,CASE WHEN tm.user_id IS NOT NULL THEN w.name END,p.visibility,p.revision,
 m.user_id IS NOT NULL,coalesce(p.owner_id=$1,false),coalesce(w.owner_id=$1,false),coalesce(m.can_publish,false),
 r.published_at,coalesce(r.object_key,''),coalesce(r.author_id=$1 AND r.restored_from IS NULL,false)
 FROM cloud_projects p JOIN cloud_workspaces w ON p.workspace_id=w.id
 LEFT JOIN cloud_team_members tm ON tm.team_id=w.id AND tm.user_id=$1
 LEFT JOIN cloud_members m ON m.project_id=p.id AND m.user_id=$1
 LEFT JOIN cloud_revisions r ON r.project_id=p.id AND r.revision=p.revision`

const workspaceAccess = `m.user_id IS NOT NULL OR w.owner_id=$1`

func scanProject(row pgx.Row) (projectInfo, error) {
	var p projectInfo
	err := row.Scan(&p.ID, &p.Name, &p.TeamID, &p.TeamName, &p.Visibility, &p.Revision, &p.CanReadHistory, &p.CanManage, &p.CanMove, &p.CanPublish, &p.PublishedAt, &p.key, &p.lastPublishedByUser)
	return p, err
}
func (s *Store) list(ctx context.Context, user string) ([]projectInfo, error) {
	rows, err := s.pool.Query(ctx, projectSelect+" WHERE "+workspaceAccess+" ORDER BY p.name,p.id", user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []projectInfo{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}
func (s *Store) project(ctx context.Context, user, id string) (projectInfo, error) {
	var viewer *string
	if user != "" {
		viewer = &user
	}
	p, err := scanProject(s.pool.QueryRow(ctx, projectSelect+" WHERE p.id=$2 AND ("+workspaceAccess+" OR p.visibility='public')", viewer, id))
	if errors.Is(err, pgx.ErrNoRows) {
		err = errDenied
	}
	return p, err
}
func (s *Store) setVisibility(ctx context.Context, owner, project, value string) error {
	if !validVisibility(value) {
		return errInvalid
	}
	result, err := s.pool.Exec(ctx, "UPDATE cloud_projects SET visibility=$3 WHERE id=$1 AND owner_id=$2", project, owner, value)
	if err == nil && result.RowsAffected() == 0 {
		return errDenied
	}
	return err
}

func (s *Store) commit(ctx context.Context, user, id, key string, base int64, restoredFrom *int64) (publicationResult, error) {
	var result publicationResult
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		workspace, err := lockWorkspace(ctx, tx, nil, &id)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `UPDATE cloud_projects p SET revision=revision+1
   WHERE id=$1 AND revision=$2 AND workspace_id=$4 AND EXISTS(SELECT 1 FROM cloud_members WHERE project_id=p.id AND user_id=$3 AND can_publish)
   RETURNING revision`, id, base, user, workspace).Scan(&result.Revision)
		if errors.Is(err, pgx.ErrNoRows) {
			return errConflict
		}
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, "INSERT INTO cloud_revisions(project_id,revision,author_id,object_key,restored_from) VALUES($1,$2,$3,$4,$5) RETURNING published_at", id, result.Revision, user, key, restoredFrom).Scan(&result.PublishedAt)
	})
	return result, err
}

type publicationResult struct {
	Revision    int64     `json:"revision"`
	PublishedAt time.Time `json:"publishedAt"`
}
