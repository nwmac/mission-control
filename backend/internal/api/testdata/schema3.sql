-- Schema 3, as written by the last version that kept projects in the database
DROP TABLE IF EXISTS items;
	CREATE TABLE IF NOT EXISTS projects (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		name       TEXT    NOT NULL,
		owner      TEXT    NOT NULL,
		repo       TEXT    NOT NULL,
		board_url  TEXT    NOT NULL DEFAULT '',
		github     TEXT    NOT NULL,
		synced_at  INTEGER NOT NULL,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);
	CREATE UNIQUE INDEX IF NOT EXISTS projects_repo ON projects (lower(owner), lower(repo));
CREATE TABLE release_plans (
		id                    INTEGER PRIMARY KEY AUTOINCREMENT,
		name                  TEXT    NOT NULL,
		description           TEXT    NOT NULL DEFAULT '',
		mode                  TEXT    NOT NULL,          -- 'separate' | 'combined'
		feature_complete_days INTEGER NOT NULL DEFAULT 0,
		bug_complete_days     INTEGER NOT NULL DEFAULT 0,
		code_complete_days    INTEGER NOT NULL DEFAULT 0,
		code_freeze_days      INTEGER NOT NULL,
		created_at            INTEGER NOT NULL,
		updated_at            INTEGER NOT NULL
	);
	CREATE UNIQUE INDEX release_plans_name ON release_plans (lower(name));

	ALTER TABLE projects ADD COLUMN release_plan_id INTEGER REFERENCES release_plans(id);
	ALTER TABLE projects ADD COLUMN sync_status TEXT NOT NULL DEFAULT 'never';
	ALTER TABLE projects ADD COLUMN sync_message TEXT NOT NULL DEFAULT '';
	ALTER TABLE projects ADD COLUMN sync_started_at INTEGER;
	ALTER TABLE projects ADD COLUMN sync_finished_at INTEGER;

	CREATE TABLE sync_state (
		project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
		resource   TEXT    NOT NULL,   -- repo | labels | milestones | issues | board
		etag       TEXT    NOT NULL DEFAULT '',
		watermark  TEXT    NOT NULL DEFAULT '',
		pages      INTEGER NOT NULL DEFAULT 0,
		synced_at  INTEGER,
		PRIMARY KEY (project_id, resource)
	);

	CREATE TABLE issues (
		project_id   INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
		number       INTEGER NOT NULL,
		is_pr        INTEGER NOT NULL,
		title        TEXT    NOT NULL,
		state        TEXT    NOT NULL,
		state_reason TEXT    NOT NULL DEFAULT '',
		author       TEXT    NOT NULL DEFAULT '',
		assignees    TEXT    NOT NULL DEFAULT '[]',
		labels       TEXT    NOT NULL DEFAULT '[]',
		milestone    INTEGER,
		comments     INTEGER NOT NULL DEFAULT 0,
		html_url     TEXT    NOT NULL,
		created_at   INTEGER NOT NULL,
		updated_at   INTEGER NOT NULL,
		closed_at    INTEGER,
		PRIMARY KEY (project_id, number)
	);
	CREATE INDEX issues_state ON issues (project_id, is_pr, state);
	CREATE INDEX issues_milestone ON issues (project_id, milestone);

	CREATE TABLE labels (
		project_id  INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
		name        TEXT    NOT NULL,
		color       TEXT    NOT NULL,
		description TEXT    NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, name)
	);

	CREATE TABLE milestones (
		project_id    INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
		number        INTEGER NOT NULL,
		title         TEXT    NOT NULL,
		description   TEXT    NOT NULL DEFAULT '',
		state         TEXT    NOT NULL,
		due_on        INTEGER,
		open_issues   INTEGER NOT NULL,
		closed_issues INTEGER NOT NULL,
		html_url      TEXT    NOT NULL,
		updated_at    INTEGER NOT NULL,
		closed_at     INTEGER,
		PRIMARY KEY (project_id, number)
	);

	CREATE TABLE boards (
		project_id    INTEGER PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
		gh_id         TEXT    NOT NULL,
		title         TEXT    NOT NULL,
		url           TEXT    NOT NULL,
		closed        INTEGER NOT NULL,
		gh_updated_at INTEGER NOT NULL,
		fields        TEXT    NOT NULL   -- JSON []github.BoardField (options carry colours)
	);

	CREATE TABLE board_items (
		project_id   INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
		item_id      TEXT    NOT NULL,
		type         TEXT    NOT NULL,
		content_type TEXT    NOT NULL DEFAULT '',
		number       INTEGER,
		repo         TEXT    NOT NULL DEFAULT '',
		title        TEXT    NOT NULL,
		url          TEXT    NOT NULL DEFAULT '',
		state        TEXT    NOT NULL DEFAULT '',
		archived     INTEGER NOT NULL,
		updated_at   INTEGER NOT NULL,
		fields       TEXT    NOT NULL,   -- JSON map[name]github.FieldValue
		PRIMARY KEY (project_id, item_id)
	);
CREATE TABLE release_dates (
		project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
		number     INTEGER NOT NULL,   -- milestone number
		date       INTEGER NOT NULL,   -- UTC midnight
		PRIMARY KEY (project_id, number)
	);
PRAGMA user_version = 3;
INSERT INTO release_plans VALUES (1,'Minor release','d','separate',25,15,0,5,1,1), (2,'Patch!','','combined',0,0,10,3,1,1);
INSERT INTO projects (id,name,owner,repo,board_url,github,synced_at,created_at,updated_at,release_plan_id,sync_status,sync_finished_at)
  VALUES (7,'My App','acme','app','https://jira.example.com/1','{"fullName":"acme/app","htmlUrl":"https://github.com/acme/app"}',1,1,1,2,'ok',1700000000000);
INSERT INTO issues (project_id,number,is_pr,title,state,html_url,created_at,updated_at) VALUES (7,1,0,'x','open','u',1,1);
INSERT INTO milestones (project_id,number,title,state,open_issues,closed_issues,html_url,updated_at) VALUES (7,1,'v1.0','open',1,0,'u',1);
INSERT INTO release_dates VALUES (7,1,1797379200000);
