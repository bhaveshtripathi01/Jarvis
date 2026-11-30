package resume

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5/pgconn"
)

var duplicate = errors.New("DUPLICATE_FILE")
var cleanupPending = errors.New("FILE_CLEANUP_PENDING")
var busy = errors.New("PROCESSING_IN_PROGRESS")
var stale = errors.New("PROFILE_REVISION_CONFLICT")
var invalid = errors.New("INVALID_REQUEST")
var idPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type Service struct {
	db    *sql.DB
	dir   string
	root  *os.Root
	limit int64
}

type Version struct {
	ID        string    `json:"id"`
	ResumeID  string    `json:"resumeId"`
	Number    int       `json:"number"`
	Filename  string    `json:"filename"`
	MIME      string    `json:"mime"`
	Bytes     int       `json:"bytes"`
	SHA       string    `json:"sha256"`
	Status    string    `json:"status"`
	ErrorCode string    `json:"errorCode,omitempty"`
	Created   time.Time `json:"createdAt"`
}

const columns = "id,resume_id,number,filename,mime,bytes,sha256,status,error_code,created_at"

func New(db *sql.DB) (*Service, error) {
	dir := os.Getenv("RESUME_STORAGE_DIR")
	if dir == "" {
		dir = "private-resumes"
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	limit := int64(10 << 20)
	if raw := os.Getenv("RESUME_MAX_BYTES"); raw != "" {
		limit, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || limit < 1024 || limit > 20<<20 {
			return nil, errors.New("RESUME_MAX_BYTES must be between 1024 and 20971520")
		}
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("resume storage requires a private directory (0700)")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return &Service{db: db, dir: dir, root: root, limit: limit}, nil
}

func (s *Service) Close() error { return s.root.Close() }

type scanner interface{ Scan(...any) error }

func readVersion(row scanner) (Version, error) {
	var v Version
	err := row.Scan(&v.ID, &v.ResumeID, &v.Number, &v.Filename, &v.MIME, &v.Bytes, &v.SHA, &v.Status, &v.ErrorCode, &v.Created)
	return v, err
}

func cleanName(raw, mime string) string {
	raw = filepath.Base(strings.ReplaceAll(raw, "\\", "/"))
	ext := ".pdf"
	if mime == docx {
		ext = ".docx"
	}
	raw = strings.TrimSuffix(raw, filepath.Ext(raw))
	var b strings.Builder
	for _, r := range raw {
		if b.Len() > 110 {
			break
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(" _-.", r) {
			b.WriteRune(r)
		}
	}
	name := strings.Trim(b.String(), " .")
	if name == "" {
		name = "resume"
	}
	return name + ext
}

func writeFile(root *os.Root, id string, data []byte) error {
	f, err := root.OpenFile(id, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

func (s *Service) upload(ctx context.Context, parent, name string, data []byte) (Version, error) {
	mime, err := documentType(data, name)
	if err != nil {
		return Version{}, err
	}
	if mime == docx {
		if _, err = extractWord(data); err != nil {
			return Version{}, err
		}
	}
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Version{}, err
	}
	defer tx.Rollback()
	// The same lock protects file reconciliation from an in-flight upload.
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(24013603)"); err != nil {
		return Version{}, err
	}
	var id string
	if err = tx.QueryRowContext(ctx, "SELECT gen_random_uuid()").Scan(&id); err != nil {
		return Version{}, err
	}
	if parent == "" {
		if err = tx.QueryRowContext(ctx, "INSERT INTO resumes DEFAULT VALUES RETURNING id").Scan(&parent); err != nil {
			return Version{}, err
		}
	} else {
		if err = tx.QueryRowContext(ctx, "SELECT id FROM resumes WHERE id=$1 FOR UPDATE", parent).Scan(&parent); err != nil {
			return Version{}, err
		}
	}
	v, err := readVersion(tx.QueryRowContext(ctx, `
		INSERT INTO resume_versions (id,resume_id,number,filename,mime,bytes,sha256)
		SELECT $1,$2,COALESCE(MAX(number),0)+1,$3,$4,$5,$6 FROM resume_versions WHERE resume_id=$2
		RETURNING `+columns, id, parent, cleanName(name, mime), mime, len(data), digest))
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.ConstraintName == "resume_versions_sha256_key" {
			return Version{}, duplicate
		}
		return Version{}, err
	}
	if err = writeFile(s.root, id, data); err != nil {
		return Version{}, err
	}
	directory, err := s.root.Open(".")
	if err != nil {
		return Version{}, err
	}
	err = errors.Join(directory.Sync(), directory.Close())
	if err != nil {
		return Version{}, err
	}
	// Keep the file on an ambiguous commit. Reconciliation removes it if the row did not commit.
	return v, tx.Commit()
}

func (s *Service) versions(ctx context.Context, parent string, limit, offset int) ([]Version, error) {
	query := "SELECT DISTINCT ON (resume_id) " + columns + " FROM resume_versions ORDER BY resume_id,number DESC"
	args := []any{limit, offset}
	if parent != "" {
		query = "SELECT " + columns + " FROM resume_versions WHERE resume_id=$3 ORDER BY number DESC"
		args = append(args, parent)
	}
	rows, err := s.db.QueryContext(ctx, "SELECT * FROM ("+query+") AS versions ORDER BY created_at DESC,id DESC LIMIT $1 OFFSET $2", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Version{}
	for rows.Next() {
		v, err := readVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Service) version(ctx context.Context, parent, id string) (Version, error) {
	if id == "" {
		return readVersion(s.db.QueryRowContext(ctx, "SELECT "+columns+" FROM resume_versions WHERE resume_id=$1 ORDER BY number DESC LIMIT 1", parent))
	}
	return readVersion(s.db.QueryRowContext(ctx, "SELECT "+columns+" FROM resume_versions WHERE resume_id=$1 AND id=$2", parent, id))
}

func (s *Service) profile(ctx context.Context, id string) (Profile, error) {
	return loadProfile(ctx, s.db, id)
}

type querier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func loadProfile(ctx context.Context, db querier, id string) (Profile, error) {
	var p Profile
	var raw []byte
	var revision int
	err := db.QueryRowContext(ctx, "SELECT revision,profile FROM resume_profiles WHERE version_id=$1 ORDER BY revision DESC LIMIT 1", id).Scan(&revision, &raw)
	if err != nil {
		return p, err
	}
	err = json.Unmarshal(raw, &p)
	p.Revision = revision
	return p, err
}

func saveProfile(ctx context.Context, tx *sql.Tx, id string, p Profile) error {
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO resume_profiles(version_id,revision,profile,embedding) VALUES($1,$2,$3,$4::vector)", id, p.Revision, raw, localVector(p.Claims))
	return err
}

type Edit struct {
	Index   *int   `json:"index,omitempty"`
	Remove  bool   `json:"remove,omitempty"`
	Section string `json:"section,omitempty"`
	Value   string `json:"value,omitempty"`
	Start   string `json:"start,omitempty"`
	End     string `json:"end,omitempty"`
}
type Review struct {
	Revision int    `json:"revision"`
	Edits    []Edit `json:"edits"`
}

func applyReview(p Profile, review Review) (Profile, error) {
	if review.Revision != p.Revision {
		return Profile{}, stale
	}
	if len(review.Edits) > 350 {
		return Profile{}, invalid
	}
	changes := make(map[int]Edit)
	for _, edit := range review.Edits {
		if edit.Index != nil {
			i := *edit.Index
			if _, exists := changes[i]; exists || i < 0 || i >= len(p.Claims) {
				return Profile{}, invalid
			}
			changes[i] = edit
		} else if edit.Remove {
			return Profile{}, invalid
		}
	}
	update := func(edit Edit, evidence *Source) (Claim, error) {
		if !validSections[edit.Section] || len(edit.Value) > 1000 || strings.TrimSpace(edit.Value) == "" {
			return Claim{}, invalid
		}
		c := Claim{Section: edit.Section, Value: strings.TrimSpace(edit.Value), Origin: "user", Confidence: "user_reviewed", Evidence: evidence}
		if edit.Start != "" || edit.End != "" {
			if (c.Section != "experience" && c.Section != "internships") || monthIndex(edit.Start) < 0 || monthIndex(edit.End) < monthIndex(edit.Start) || edit.End > time.Now().UTC().Format("2006-01") {
				return Claim{}, invalid
			}
			c.Start, c.End = edit.Start, edit.End
		}
		if c.Section == "skills" {
			for _, s := range catalog {
				if s.aliases.MatchString(c.Value) {
					c.Canonical, c.Category = s.name, s.category
					break
				}
			}
		}
		assignFields(&c)
		return c, nil
	}
	result := []Claim{}
	for i, c := range p.Claims {
		edit, changed := changes[i]
		switch {
		case !changed:
			result = append(result, c)
		case !edit.Remove:
			c, err := update(edit, c.Evidence)
			if err != nil {
				return Profile{}, err
			}
			result = append(result, c)
		}
	}
	for _, edit := range review.Edits {
		if edit.Index == nil {
			c, err := update(edit, nil)
			if err != nil {
				return Profile{}, err
			}
			result = append(result, c)
		}
	}
	if len(result) > 400 {
		return Profile{}, invalid
	}
	p.Claims = result
	p.Reviewed = true
	p.Revision++
	p.ExperienceMonths = duration(result)
	return p, nil
}
func (s *Service) review(ctx context.Context, id string, review Review) (Profile, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Profile{}, err
	}
	defer tx.Rollback()
	var status string
	if err = tx.QueryRowContext(ctx, "SELECT status FROM resume_versions WHERE id=$1 FOR UPDATE", id).Scan(&status); err != nil {
		return Profile{}, err
	}
	if status != "ready" {
		return Profile{}, busy
	}
	p, err := loadProfile(ctx, tx, id)
	if err != nil {
		return Profile{}, err
	}
	p, err = applyReview(p, review)
	if err != nil {
		return Profile{}, err
	}
	if err = saveProfile(ctx, tx, id, p); err != nil {
		return Profile{}, err
	}
	return p, tx.Commit()
}

func (s *Service) remove(ctx context.Context, parent string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = tx.QueryRowContext(ctx, "SELECT id FROM resumes WHERE id=$1 FOR UPDATE", parent).Scan(&parent); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO resume_file_cleanup SELECT id FROM resume_versions WHERE resume_id=$1", parent); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM resumes WHERE id=$1", parent); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if s.cleanup(ctx, false) != nil {
		return cleanupPending
	}
	var pending bool
	if err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM resume_file_cleanup)").Scan(&pending); err != nil || pending {
		return cleanupPending
	}
	return nil
}

func (s *Service) cleanup(ctx context.Context, orphans bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(24013603)"); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "SELECT id FROM resume_file_cleanup LIMIT 100")
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	if orphans {
		dir, err := s.root.Open(".")
		if err != nil {
			return err
		}
		defer dir.Close()
		names, err := dir.Readdirnames(-1)
		if err != nil {
			return err
		}
		for _, name := range names {
			if !idPattern.MatchString(name) {
				continue
			}
			var existing bool
			if err = tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM resume_versions WHERE id=$1)", name).Scan(&existing); err != nil {
				return err
			}
			if !existing {
				ids = append(ids, name)
			}
		}
	}
	for _, id := range ids {
		if err = s.root.Remove(id); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("private cleanup failed: %w", err)
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM resume_file_cleanup WHERE id=$1", id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
