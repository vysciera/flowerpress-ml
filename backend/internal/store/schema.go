package store

// migrations are applied in order, each once, inside a transaction. Never
// edit a released step; add a new one.
var migrations = []string{
	// 1: the whole model.
	`
CREATE TABLE owner (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	username TEXT NOT NULL,
	password_hash TEXT NOT NULL,
	recovery_hash TEXT NOT NULL,
	session_version INTEGER NOT NULL DEFAULT 1,
	avatar TEXT REFERENCES materials(sha) ON DELETE SET NULL,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL
);

CREATE TABLE materials (
	sha TEXT PRIMARY KEY,
	mime TEXT NOT NULL,
	size INTEGER NOT NULL,
	width INTEGER NOT NULL DEFAULT 0,
	height INTEGER NOT NULL DEFAULT 0,
	duration_ms INTEGER NOT NULL DEFAULT 0,
	frames INTEGER NOT NULL DEFAULT 0,
	pages INTEGER NOT NULL DEFAULT 0,
	orientation INTEGER NOT NULL DEFAULT 1,
	exif TEXT NOT NULL DEFAULT '{}',
	original_name TEXT NOT NULL DEFAULT '',
	title TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL
);

CREATE TABLE renditions (
	sha TEXT NOT NULL REFERENCES materials(sha) ON DELETE CASCADE,
	name TEXT NOT NULL,
	status TEXT NOT NULL CHECK (status IN ('pending','ready','failed','unsupported')),
	mime TEXT NOT NULL DEFAULT '',
	ext TEXT NOT NULL DEFAULT '',
	width INTEGER NOT NULL DEFAULT 0,
	height INTEGER NOT NULL DEFAULT 0,
	size INTEGER NOT NULL DEFAULT 0,
	error TEXT NOT NULL DEFAULT '',
	updated_at INTEGER NOT NULL,
	PRIMARY KEY (sha, name)
);

CREATE TABLE nodes (
	id TEXT PRIMARY KEY,
	kind TEXT NOT NULL CHECK (kind IN ('project','article','artifact','exhibition','photograph','application')),
	form TEXT NOT NULL DEFAULT '',
	key TEXT NOT NULL UNIQUE,
	slug TEXT UNIQUE,
	title TEXT NOT NULL DEFAULT '',
	summary TEXT NOT NULL DEFAULT '',
	body TEXT NOT NULL DEFAULT '',
	date TEXT NOT NULL DEFAULT '',
	attributes TEXT NOT NULL DEFAULT '{}',
	cover TEXT REFERENCES nodes(id) ON DELETE SET NULL,
	lifecycle TEXT NOT NULL DEFAULT 'draft' CHECK (lifecycle IN ('draft','published','archived')),
	visibility TEXT NOT NULL DEFAULT 'public' CHECK (visibility IN ('public','unlisted','private')),
	password_hash TEXT NOT NULL DEFAULT '',
	password_hint TEXT NOT NULL DEFAULT '',
	publish_at INTEGER,
	unpublish_at INTEGER,
	published_at INTEGER,
	archived_at INTEGER,
	sort_order INTEGER NOT NULL DEFAULT 0,
	published_revision INTEGER,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL
);
CREATE INDEX nodes_kind ON nodes(kind, lifecycle);

CREATE TABLE node_aliases (
	alias TEXT PRIMARY KEY,
	node_id TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE
);

CREATE TABLE edges (
	id INTEGER PRIMARY KEY,
	source TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
	target TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
	kind TEXT NOT NULL CHECK (kind IN ('contains','precedes','derives','references','relates')),
	label TEXT NOT NULL DEFAULT '',
	directed INTEGER NOT NULL DEFAULT 0,
	position INTEGER NOT NULL DEFAULT 0,
	joined INTEGER NOT NULL DEFAULT 0,
	context TEXT NOT NULL DEFAULT '{}',
	visibility TEXT NOT NULL DEFAULT 'public' CHECK (visibility IN ('public','private')),
	derived INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL,
	CHECK (source <> target)
);
CREATE INDEX edges_source ON edges(source, kind, position);
CREATE INDEX edges_target ON edges(target, kind);
CREATE UNIQUE INDEX edges_unique ON edges(source, target, kind, label, derived) WHERE kind <> 'contains';

CREATE TABLE links (
	node_id TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
	role TEXT NOT NULL CHECK (role IN ('subject','audio','file')),
	position INTEGER NOT NULL,
	sha TEXT NOT NULL REFERENCES materials(sha) ON DELETE RESTRICT,
	context TEXT NOT NULL DEFAULT '{}',
	PRIMARY KEY (node_id, role, position)
);
CREATE INDEX links_sha ON links(sha);

CREATE TABLE revisions (
	node_id TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
	number INTEGER NOT NULL,
	snapshot TEXT NOT NULL,
	note TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	PRIMARY KEY (node_id, number)
);

CREATE TABLE published (
	node_id TEXT PRIMARY KEY REFERENCES nodes(id) ON DELETE CASCADE,
	revision INTEGER NOT NULL,
	snapshot TEXT NOT NULL,
	published_at INTEGER NOT NULL
);

CREATE TABLE published_materials (
	node_id TEXT NOT NULL REFERENCES published(node_id) ON DELETE CASCADE,
	sha TEXT NOT NULL,
	PRIMARY KEY (node_id, sha)
);
CREATE INDEX published_materials_sha ON published_materials(sha);

-- Nodes a published snapshot shows: contained items, its cover, and what its
-- text references. Photographs reached this way lend their materials to it.
CREATE TABLE published_members (
	source TEXT NOT NULL REFERENCES published(node_id) ON DELETE CASCADE,
	target TEXT NOT NULL,
	via TEXT NOT NULL CHECK (via IN ('contains','cover','references')),
	PRIMARY KEY (source, target, via)
);
CREATE INDEX published_members_target ON published_members(target, via);

CREATE TABLE review_links (
	id INTEGER PRIMARY KEY,
	node_id TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
	label TEXT NOT NULL DEFAULT '',
	token_hash TEXT NOT NULL UNIQUE,
	expires_at INTEGER NOT NULL,
	revoked_at INTEGER,
	last_used_at INTEGER,
	created_at INTEGER NOT NULL
);

CREATE TABLE settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL,
	updated_at INTEGER NOT NULL
);

CREATE TABLE listening_tracks (
	id INTEGER PRIMARY KEY,
	played_at INTEGER NOT NULL,
	artist TEXT NOT NULL,
	track TEXT NOT NULL,
	album TEXT NOT NULL DEFAULT '',
	url TEXT NOT NULL DEFAULT '',
	image_url TEXT NOT NULL DEFAULT '',
	now_playing INTEGER NOT NULL DEFAULT 0,
	fetched_at INTEGER NOT NULL,
	UNIQUE (played_at, artist, track)
);

CREATE TABLE listening_publications (
	id INTEGER PRIMARY KEY,
	kind TEXT NOT NULL,
	payload TEXT NOT NULL,
	published_at INTEGER NOT NULL
);

CREATE TABLE audit (
	id INTEGER PRIMARY KEY,
	at INTEGER NOT NULL,
	action TEXT NOT NULL,
	subject TEXT NOT NULL DEFAULT '',
	detail TEXT NOT NULL DEFAULT '',
	ip TEXT NOT NULL DEFAULT ''
);

CREATE TABLE jobs (
	id INTEGER PRIMARY KEY,
	kind TEXT NOT NULL,
	subject TEXT NOT NULL,
	attempts INTEGER NOT NULL DEFAULT 0,
	error TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	UNIQUE (kind, subject)
);
`,
}
