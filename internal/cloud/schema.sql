CREATE TABLE IF NOT EXISTS cloud_users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email text NOT NULL UNIQUE,
    password_hash bytea NOT NULL
);
CREATE TABLE IF NOT EXISTS cloud_instance_admin (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    user_id uuid NOT NULL REFERENCES cloud_users
);
CREATE TABLE IF NOT EXISTS cloud_workspaces (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id uuid NOT NULL REFERENCES cloud_users,
    name text NOT NULL
);
CREATE TABLE IF NOT EXISTS cloud_sessions (
    digest bytea PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES cloud_users,
    expires_at timestamptz NOT NULL
);
CREATE TABLE IF NOT EXISTS cloud_projects (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES cloud_workspaces,
    name text NOT NULL,
    revision bigint NOT NULL DEFAULT 0,
    UNIQUE (workspace_id, name)
);
CREATE TABLE IF NOT EXISTS cloud_members (
    project_id uuid NOT NULL REFERENCES cloud_projects,
    user_id uuid NOT NULL REFERENCES cloud_users,
    can_publish boolean NOT NULL DEFAULT false,
    PRIMARY KEY (project_id, user_id)
);
CREATE INDEX IF NOT EXISTS cloud_members_user ON cloud_members(user_id);
CREATE TABLE IF NOT EXISTS cloud_revisions (
    project_id uuid NOT NULL REFERENCES cloud_projects,
    revision bigint NOT NULL CHECK (revision > 0),
    author_id uuid NOT NULL REFERENCES cloud_users,
    published_at timestamptz NOT NULL DEFAULT now(),
    object_key text NOT NULL,
    PRIMARY KEY (project_id, revision)
);

-- Before project invitations, every project was created by its personal workspace owner.
ALTER TABLE cloud_projects ADD COLUMN IF NOT EXISTS owner_id uuid REFERENCES cloud_users;
UPDATE cloud_projects p SET owner_id=w.owner_id
FROM cloud_workspaces w WHERE p.workspace_id=w.id AND p.owner_id IS NULL;
ALTER TABLE cloud_projects ALTER COLUMN owner_id SET NOT NULL;

CREATE TABLE IF NOT EXISTS cloud_invitations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES cloud_projects,
    email text NOT NULL,
    digest bytea NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    accepted_at timestamptz,
    UNIQUE (project_id, email)
);

ALTER TABLE cloud_revisions ADD COLUMN IF NOT EXISTS restored_from bigint
    CHECK (restored_from > 0 AND restored_from < revision);

ALTER TABLE cloud_projects ADD COLUMN IF NOT EXISTS visibility text NOT NULL DEFAULT 'private'
    CHECK (visibility IN ('private', 'public'));

-- All workspaces created before team support are personal.
ALTER TABLE cloud_workspaces ADD COLUMN IF NOT EXISTS kind text NOT NULL DEFAULT 'personal'
    CHECK (kind IN ('personal', 'team'));
CREATE UNIQUE INDEX IF NOT EXISTS cloud_personal_workspace ON cloud_workspaces(owner_id) WHERE kind='personal';
CREATE TABLE IF NOT EXISTS cloud_team_members (
    team_id uuid NOT NULL REFERENCES cloud_workspaces,
    user_id uuid NOT NULL REFERENCES cloud_users,
    PRIMARY KEY (team_id, user_id)
);
CREATE INDEX IF NOT EXISTS cloud_team_members_user ON cloud_team_members(user_id);

ALTER TABLE cloud_invitations ADD COLUMN IF NOT EXISTS team_id uuid REFERENCES cloud_workspaces
    CHECK (num_nonnulls(project_id, team_id)=1);
ALTER TABLE cloud_invitations ALTER COLUMN project_id DROP NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS cloud_team_invited_email ON cloud_invitations(team_id,email);
