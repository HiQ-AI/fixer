package core

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
)

const timeFmt = "2006-01-02T15:04:05.000Z"

type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type Service struct {
	DB     *sql.DB
	Loc    *time.Location
	Prefix string
}

func New(db *sql.DB, loc *time.Location, prefix string) *Service {
	return &Service{DB: db, Loc: loc, Prefix: prefix}
}

func (s *Service) Ref(id int64) string {
	return s.Prefix + "-" + strconv.FormatInt(id, 10)
}

func (s *Service) ParseRef(ref string) (int64, error) {
	v := strings.TrimPrefix(strings.TrimSpace(ref), "#")
	if i := strings.LastIndex(v, "-"); i >= 0 {
		if !strings.EqualFold(v[:i], s.Prefix) {
			return 0, BadRequest("invalid_task", "任务编号无效：%s", ref)
		}
		v = v[i+1:]
	}
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil || id <= 0 {
		return 0, BadRequest("invalid_task", "任务编号无效：%s", ref)
	}
	return id, nil
}

func (s *Service) parseRefs(refs []string) ([]int64, error) {
	ids := make([]int64, 0, len(refs))
	for _, r := range refs {
		id, err := s.ParseRef(r)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func now() time.Time { return time.Now().UTC() }

func ts(t time.Time) string { return t.UTC().Format(timeFmt) }

func parseTS(s string) time.Time {
	t, err := time.Parse(timeFmt, s)
	if err != nil {
		panic(err)
	}
	return t
}

func parseNullTS(s sql.NullString) *time.Time {
	if !s.Valid {
		return nil
	}
	t := parseTS(s.String)
	return &t
}

func nullTS(t *time.Time) any {
	if t == nil {
		return nil
	}
	return ts(*t)
}

func HashSecret(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func randomSecret(prefix string) string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return prefix + hex.EncodeToString(b)
}

func (s *Service) tx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

type rec struct {
	subject   string
	subjectID int64
	kind      string
	from, to  *int
	content   string
}

func writeRecord(ctx context.Context, q querier, a Actor, r rec) error {
	_, err := q.ExecContext(ctx, `INSERT INTO records (subject, subject_id, actor_id, subagent, kind, from_stage, to_stage, content, at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.subject, r.subjectID, a.ID, a.Subagent, r.kind, r.from, r.to, r.content, ts(now()))
	return err
}

func intp(i int) *int { return &i }

func isNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }
