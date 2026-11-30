-- +goose Up
CREATE TABLE resumes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE resume_versions (
    id uuid PRIMARY KEY,
    resume_id uuid NOT NULL REFERENCES resumes ON DELETE CASCADE,
    number integer NOT NULL CHECK (number > 0),
    filename text NOT NULL,
    mime text NOT NULL CHECK (mime IN ('application/pdf','application/vnd.openxmlformats-officedocument.wordprocessingml.document')),
    bytes integer NOT NULL CHECK (bytes > 0),
    sha256 text NOT NULL UNIQUE CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','processing','ready','failed')),
    error_code text NOT NULL DEFAULT '',
    started_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (resume_id, number)
);
CREATE INDEX resume_processing ON resume_versions (created_at) WHERE status IN ('pending','processing');
CREATE TABLE resume_profiles (
    version_id uuid NOT NULL REFERENCES resume_versions ON DELETE CASCADE,
    revision integer NOT NULL CHECK (revision > 0),
    profile jsonb NOT NULL CHECK (jsonb_typeof(profile) = 'object'),
    embedding vector(128) NOT NULL,
    embedding_model text NOT NULL DEFAULT 'local-skill-hash-v1',
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (version_id, revision)
);
CREATE TABLE resume_file_cleanup (id uuid PRIMARY KEY);

-- +goose Down
DROP TABLE resume_file_cleanup;
DROP TABLE resume_profiles;
DROP TABLE resume_versions;
DROP TABLE resumes;
