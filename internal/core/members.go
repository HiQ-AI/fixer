package core

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const memberCols = `m.id, m.kind, m.name, m.avatar, m.owner_id, COALESCE(o.name, ''), m.is_admin, COALESCE(m.dingtalk_userid, ''), COALESCE(m.oidc_sub, ''), m.email, m.disabled, m.created_at`
const memberFrom = ` FROM members m LEFT JOIN members o ON o.id = m.owner_id `

func scanMember(sc interface{ Scan(...any) error }) (Member, error) {
	var m Member
	var owner sql.NullInt64
	var created string
	if err := sc.Scan(&m.ID, &m.Kind, &m.Name, &m.Avatar, &owner, &m.Owner, &m.IsAdmin, &m.DingTalkUserID, &m.OIDCSub, &m.Email, &m.Disabled, &created); err != nil {
		return m, err
	}
	if owner.Valid {
		m.OwnerID = &owner.Int64
	}
	m.OIDCBound = m.OIDCSub != ""
	m.CreatedAt = parseTS(created)
	return m, nil
}

const memberInUse = `(EXISTS (SELECT 1 FROM tasks x WHERE x.requester_id = m.id OR x.waiting_on_id = m.id)
  OR EXISTS (SELECT 1 FROM task_waits x WHERE x.on_member_id = m.id OR x.asked_by_id = m.id OR x.resolved_by_id = m.id)
  OR EXISTS (SELECT 1 FROM stages x WHERE x.assignee_id = m.id)
  OR EXISTS (SELECT 1 FROM projects x WHERE x.owner_id = m.id)
  OR EXISTS (SELECT 1 FROM members x WHERE x.owner_id = m.id)
  OR EXISTS (SELECT 1 FROM templates x WHERE x.created_by = m.id)
  OR EXISTS (SELECT 1 FROM criteria x WHERE x.checked_by = m.id)
  OR EXISTS (SELECT 1 FROM records x WHERE x.actor_id = m.id AND NOT (x.subject = 'member' AND x.subject_id = m.id)))`

func getMember(ctx context.Context, q querier, where string, args ...any) (Member, error) {
	m, err := scanMember(q.QueryRowContext(ctx, `SELECT `+memberCols+memberFrom+` WHERE `+where, args...))
	return m, err
}

func memberByName(ctx context.Context, q querier, name string) (Member, error) {
	name = strings.TrimSpace(name)
	m, err := getMember(ctx, q, `m.name = ?`, name)
	if isNoRows(err) {
		return m, BadRequest("member_not_found", "成员不存在：%s", name)
	}
	if err == nil && m.Disabled {
		return m, BadRequest("member_disabled", "成员已停用：%s", name)
	}
	return m, err
}

func assignableMemberByName(ctx context.Context, q querier, name string) (Member, error) {
	m, err := memberByName(ctx, q, name)
	if err != nil {
		return m, err
	}
	if m.Kind == "human" {
		var agents []string
		err := eachRow(ctx, q, `SELECT name FROM members WHERE kind = 'agent' AND disabled = 0 AND owner_id = `+strconv.FormatInt(m.ID, 10)+` ORDER BY name`, func(r *sql.Rows) error {
			var n string
			if err := r.Scan(&n); err != nil {
				return err
			}
			agents = append(agents, n)
			return nil
		})
		if err != nil {
			return m, err
		}
		if len(agents) > 0 {
			return m, BadRequest("human_not_assignable", "不能直接派给真人 %s；可改派其名下的 agent：%s", m.Name, strings.Join(agents, "、"))
		}
		return m, BadRequest("human_not_assignable", "不能直接派给真人 %s，只能指派给 agent 或 service 成员", m.Name)
	}
	return m, nil
}

func (s *Service) MemberByID(ctx context.Context, id int64) (Member, error) {
	m, err := getMember(ctx, s.DB, `m.id = ?`, id)
	if isNoRows(err) {
		return m, NotFound("成员不存在")
	}
	return m, err
}

func (s *Service) Members(ctx context.Context, a Actor) ([]Member, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+memberCols+`, NOT `+memberInUse+memberFrom+` ORDER BY m.kind DESC, m.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		var free bool
		m, err := scanMember(scanWith{rows, &free})
		if err != nil {
			return nil, err
		}
		m.Deletable = a.IsAdmin && free && m.ID != a.ID
		if a.Kind != "human" {
			m.Email, m.DingTalkUserID, m.OIDCSub, m.OIDCBound = "", "", "", false
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

type scanWith struct {
	rows  *sql.Rows
	extra *bool
}

func (w scanWith) Scan(dest ...any) error { return w.rows.Scan(append(dest, w.extra)...) }

func (s *Service) HasAdmin(ctx context.Context) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM members WHERE is_admin = 1 AND disabled = 0`).Scan(&n)
	return n > 0, err
}

func validName(name string) error {
	if strings.TrimSpace(name) != name || name == "" {
		return BadRequest("invalid_name", "名字不能为空或带首尾空格")
	}
	if strings.ContainsAny(name, ",:=#") {
		return BadRequest("invalid_name", "名字不能包含 , : = #")
	}
	return nil
}

func nameTaken(ctx context.Context, q querier, name string, except int64) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM members WHERE name = ? AND id <> ?`, name, except).Scan(&n)
	return n > 0, err
}

func uniqueName(ctx context.Context, q querier, base string, except int64) (string, error) {
	name := base
	for i := 2; ; i++ {
		taken, err := nameTaken(ctx, q, name, except)
		if err != nil || !taken {
			return name, err
		}
		name = base + "-" + strconv.Itoa(i)
	}
}

func insertMember(ctx context.Context, q querier, kind, name string, ownerID *int64, admin bool, dingtalk, oidcSub, email string) (int64, error) {
	if err := validName(name); err != nil {
		return 0, err
	}
	taken, err := nameTaken(ctx, q, name, 0)
	if err != nil {
		return 0, err
	}
	if taken {
		return 0, BadRequest("name_taken", "名字已被使用：%s", name)
	}
	res, err := q.ExecContext(ctx, `INSERT INTO members (kind, name, owner_id, is_admin, dingtalk_userid, oidc_sub, email, created_at) VALUES (?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?)`,
		kind, name, ownerID, admin, dingtalk, oidcSub, email, ts(now()))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Service) Setup(ctx context.Context, name string) (Member, error) {
	var m Member
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM members WHERE is_admin = 1`).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return Forbidden("已经完成初始化")
		}
		id, err := insertMember(ctx, tx, "human", name, nil, true, "", "", "")
		if err != nil {
			return err
		}
		m, err = getMember(ctx, tx, `m.id = ?`, id)
		if err != nil {
			return err
		}
		return writeRecord(ctx, tx, Actor{Member: m}, rec{subject: "member", subjectID: id, kind: "created", content: "初始化管理员 " + name})
	})
	return m, err
}

func (s *Service) CreateMember(ctx context.Context, a Actor, kind, name, owner string) (Member, string, error) {
	if !a.IsAdmin {
		return Member{}, "", Forbidden("需要管理员")
	}
	if kind != "human" && kind != "agent" && kind != "service" {
		return Member{}, "", BadRequest("invalid_kind", "成员类型只能是 human、agent 或 service")
	}
	var m Member
	var token string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var ownerID *int64
		if owner != "" {
			o, err := memberByName(ctx, tx, owner)
			if err != nil {
				return err
			}
			if o.Kind != "human" {
				return BadRequest("invalid_owner", "归属人必须是人")
			}
			ownerID = &o.ID
		}
		if kind != "agent" && ownerID != nil {
			return BadRequest("invalid_owner", "只有 agent 可以设归属人")
		}
		id, err := insertMember(ctx, tx, kind, name, ownerID, false, "", "", "")
		if err != nil {
			return err
		}
		content := "创建成员 " + name
		if kind != "human" {
			token, err = insertToken(ctx, tx, id, "", nil)
			if err != nil {
				return err
			}
			content = "创建 " + kind + " " + name
		}
		if err := writeRecord(ctx, tx, a, rec{subject: "member", subjectID: id, kind: "created", content: content}); err != nil {
			return err
		}
		m, err = getMember(ctx, tx, `m.id = ?`, id)
		return err
	})
	return m, token, err
}

type MemberPatch struct {
	Name     *string `json:"name"`
	Kind     *string `json:"kind"`
	IsAdmin  *bool   `json:"is_admin"`
	Disabled *bool   `json:"disabled"`
	Owner    *string `json:"owner"`
}

func (p MemberPatch) onlyName() bool {
	rest := p
	rest.Name = nil
	return p.Name != nil && rest == MemberPatch{}
}

func (s *Service) UpdateMember(ctx context.Context, a Actor, id int64, p MemberPatch) (Member, error) {
	var m Member
	err := s.tx(ctx, func(tx *sql.Tx) error {
		cur, err := getMember(ctx, tx, `m.id = ?`, id)
		if isNoRows(err) {
			return NotFound("成员不存在")
		}
		if err != nil {
			return err
		}
		owner := cur.Kind == "agent" && cur.OwnerID != nil && *cur.OwnerID == a.ID
		self := cur.Kind == "human" && cur.ID == a.ID
		switch {
		case a.IsAdmin:
		case owner && p.IsAdmin == nil && p.Disabled == nil && p.Owner == nil && p.Kind == nil:
		case self && p.onlyName():
		default:
			return Forbidden("需要管理员或 agent 负责人")
		}
		label := cur.Name
		var changes []string
		if p.Name != nil {
			change, err := renameMember(ctx, tx, cur, strings.TrimSpace(*p.Name))
			if err != nil {
				return err
			}
			if change != "" {
				changes = append(changes, change)
				cur.Name = strings.TrimSpace(*p.Name)
			}
		}
		ownerSet := false
		if p.Kind != nil && *p.Kind != cur.Kind {
			change, err := switchKind(ctx, tx, a, cur, *p.Kind, p.Owner)
			if err != nil {
				return err
			}
			changes = append(changes, change)
			cur.Kind, cur.IsAdmin, ownerSet = *p.Kind, false, true
		}
		if p.IsAdmin != nil {
			if cur.Kind != "human" && *p.IsAdmin {
				return BadRequest("invalid_admin", "agent 不能做管理员")
			}
			if _, err := tx.ExecContext(ctx, `UPDATE members SET is_admin = ? WHERE id = ?`, *p.IsAdmin, id); err != nil {
				return err
			}
			if *p.IsAdmin != cur.IsAdmin {
				changes = append(changes, boolWord(*p.IsAdmin, "设为管理员", "取消管理员"))
			}
		}
		if p.Disabled != nil && *p.Disabled != cur.Disabled {
			change, err := setDisabled(ctx, tx, cur, *p.Disabled)
			if err != nil {
				return err
			}
			changes = append(changes, change)
			cur.Disabled = *p.Disabled
		}
		if p.Owner != nil && !ownerSet {
			if cur.Kind != "agent" {
				return BadRequest("invalid_owner", "只有 agent 可以设归属人")
			}
			var ownerID *int64
			if *p.Owner != "" {
				o, err := memberByName(ctx, tx, *p.Owner)
				if err != nil {
					return err
				}
				if o.Kind != "human" {
					return BadRequest("invalid_owner", "归属人必须是人")
				}
				ownerID = &o.ID
			}
			if _, err := tx.ExecContext(ctx, `UPDATE members SET owner_id = ? WHERE id = ?`, ownerID, id); err != nil {
				return err
			}
			changes = append(changes, "归属人 → "+*p.Owner)
		}
		if len(changes) > 0 {
			if err := writeRecord(ctx, tx, a, rec{subject: "member", subjectID: id, kind: "updated", content: label + "：" + strings.Join(changes, "，")}); err != nil {
				return err
			}
		}
		m, err = getMember(ctx, tx, `m.id = ?`, id)
		return err
	})
	return m, err
}

func renameMember(ctx context.Context, tx *sql.Tx, cur Member, name string) (string, error) {
	if name == cur.Name {
		return "", nil
	}
	if cur.Disabled {
		return "", BadRequest("member_disabled", "%s 已停用，先启用再改名", cur.Name)
	}
	if cur.Kind == "human" && (cur.DingTalkUserID != "" || cur.OIDCSub != "") {
		return "", Forbidden("%s 的名字跟随钉钉或企业登录，不能手动修改", cur.Name)
	}
	if err := validName(name); err != nil {
		return "", err
	}
	taken, err := nameTaken(ctx, tx, name, cur.ID)
	if err != nil {
		return "", err
	}
	if taken {
		return "", BadRequest("name_taken", "名字已被使用：%s", name)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE members SET name = ? WHERE id = ?`, name, cur.ID); err != nil {
		return "", err
	}
	return "改名 " + cur.Name + " → " + name, nil
}

func switchKind(ctx context.Context, tx *sql.Tx, a Actor, cur Member, kind string, owner *string) (string, error) {
	if cur.ID == a.ID {
		return "", BadRequest("invalid_kind", "不能切换自己的类型")
	}
	if cur.Kind == "human" {
		var agents int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM members WHERE owner_id = ?`, cur.ID).Scan(&agents); err != nil {
			return "", err
		}
		if agents > 0 {
			return "", BadRequest("has_agents", "%s 名下还有 %d 个 agent，先把它们改到别人名下", cur.Name, agents)
		}
	}
	switch kind {
	case "service":
		if cur.DingTalkUserID != "" || cur.OIDCSub != "" {
			return "", BadRequest("invalid_kind", "已绑定登录身份的成员不能转为服务账号")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE members SET kind = 'service', owner_id = NULL, is_admin = 0 WHERE id = ?`, cur.ID); err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE member_id = ?`, cur.ID); err != nil {
			return "", err
		}
		return "切成服务账号", nil
	case "agent":
		if owner == nil || strings.TrimSpace(*owner) == "" {
			return "", BadRequest("invalid_owner", "切成 agent 需要指定归属人")
		}
		o, err := memberByName(ctx, tx, *owner)
		if err != nil {
			return "", err
		}
		if o.Kind != "human" || o.ID == cur.ID {
			return "", BadRequest("invalid_owner", "归属人必须是另一个人")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE members SET kind = 'agent', owner_id = ?, is_admin = 0 WHERE id = ?`, o.ID, cur.ID); err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE member_id = ?`, cur.ID); err != nil {
			return "", err
		}
		return "切成 agent，归属人 " + o.Name, nil
	case "human":
		if _, err := tx.ExecContext(ctx, `UPDATE members SET kind = 'human', owner_id = NULL WHERE id = ?`, cur.ID); err != nil {
			return "", err
		}
		return "切成人", nil
	default:
		return "", BadRequest("invalid_kind", "成员类型只能是 human、agent 或 service")
	}
}

const disabledMark = "（已停用）"

func setDisabled(ctx context.Context, tx *sql.Tx, cur Member, disabled bool) (string, error) {
	if disabled {
		name, err := uniqueName(ctx, tx, cur.Name+disabledMark, cur.ID)
		if err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE members SET disabled = 1, former_name = ?, name = ? WHERE id = ?`, cur.Name, name, cur.ID); err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE member_id = ?`, cur.ID); err != nil {
			return "", err
		}
		return "停用", nil
	}
	var former string
	if err := tx.QueryRowContext(ctx, `SELECT former_name FROM members WHERE id = ?`, cur.ID).Scan(&former); err != nil {
		return "", err
	}
	name := cur.Name
	if former != "" {
		var err error
		if name, err = uniqueName(ctx, tx, former, cur.ID); err != nil {
			return "", err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE members SET disabled = 0, former_name = '', name = ? WHERE id = ?`, name, cur.ID); err != nil {
		return "", err
	}
	if name != cur.Name {
		return "启用，名字恢复为 " + name, nil
	}
	return "启用", nil
}

func (s *Service) DeleteMember(ctx context.Context, a Actor, id int64) error {
	if !a.IsAdmin {
		return Forbidden("需要管理员")
	}
	if id == a.ID {
		return BadRequest("invalid_member", "不能删除自己")
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		cur, err := getMember(ctx, tx, `m.id = ?`, id)
		if isNoRows(err) {
			return NotFound("成员不存在")
		}
		if err != nil {
			return err
		}
		var used bool
		if err := tx.QueryRowContext(ctx, `SELECT `+memberInUse+` FROM members m WHERE m.id = ?`, id).Scan(&used); err != nil {
			return err
		}
		if used {
			return BadRequest("member_in_use", "%s 参与过任务或留有操作记录，不能删除，可以停用", cur.Name)
		}
		for _, q := range []string{
			`DELETE FROM tokens WHERE member_id = ?`,
			`DELETE FROM sessions WHERE member_id = ?`,
			`DELETE FROM notices WHERE member_id = ?`,
			`DELETE FROM records WHERE subject = 'member' AND subject_id = ?`,
			`DELETE FROM members WHERE id = ?`,
		} {
			if _, err := tx.ExecContext(ctx, q, id); err != nil {
				return err
			}
		}
		return writeRecord(ctx, tx, a, rec{subject: "config", subjectID: 0, kind: "updated", content: "删除成员 " + cur.Name})
	})
}

func boolWord(b bool, yes, no string) string {
	if b {
		return yes
	}
	return no
}

func insertToken(ctx context.Context, q querier, memberID int64, label string, expiresAt *time.Time) (string, error) {
	raw := randomSecret("fx_")
	_, err := q.ExecContext(ctx, `INSERT INTO tokens (member_id, hash, label, created_at, expires_at) VALUES (?, ?, ?, ?, ?)`, memberID, HashSecret(raw), label, ts(now()), nullTS(expiresAt))
	return raw, err
}

func (s *Service) CreateToken(ctx context.Context, a Actor, memberID int64, label string, expiresAt *time.Time) (string, error) {
	if !a.IsAdmin && a.ID != memberID {
		return "", Forbidden("只能给自己创建令牌")
	}
	if expiresAt != nil && !expiresAt.After(now()) {
		return "", BadRequest("invalid_expiry", "令牌过期时间必须在未来")
	}
	var raw string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		m, err := getMember(ctx, tx, `m.id = ?`, memberID)
		if isNoRows(err) {
			return NotFound("成员不存在")
		}
		if err != nil {
			return err
		}
		raw, err = insertToken(ctx, tx, memberID, label, expiresAt)
		if err != nil {
			return err
		}
		return writeRecord(ctx, tx, a, rec{subject: "member", subjectID: memberID, kind: "created", content: "为 " + m.Name + " 创建令牌 " + label})
	})
	return raw, err
}

func (s *Service) Tokens(ctx context.Context, a Actor, memberID int64) ([]Token, error) {
	if !a.IsAdmin && a.ID != memberID {
		return nil, Forbidden("只能查看自己的令牌")
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, member_id, label, created_at, last_used_at, expires_at FROM tokens WHERE member_id = ? ORDER BY id`, memberID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Token{}
	for rows.Next() {
		var t Token
		var created string
		var used, expires sql.NullString
		if err := rows.Scan(&t.ID, &t.MemberID, &t.Label, &created, &used, &expires); err != nil {
			return nil, err
		}
		t.CreatedAt = parseTS(created)
		t.LastUsedAt = parseNullTS(used)
		t.ExpiresAt = parseNullTS(expires)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Service) DeleteToken(ctx context.Context, a Actor, id int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var memberID int64
		var label string
		err := tx.QueryRowContext(ctx, `SELECT member_id, label FROM tokens WHERE id = ?`, id).Scan(&memberID, &label)
		if isNoRows(err) {
			return NotFound("令牌不存在")
		}
		if err != nil {
			return err
		}
		if !a.IsAdmin && a.ID != memberID {
			return Forbidden("只能删除自己的令牌")
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM tokens WHERE id = ?`, id); err != nil {
			return err
		}
		content := "吊销令牌 #" + strconv.FormatInt(id, 10)
		if label != "" {
			content += "（" + label + "）"
		}
		return writeRecord(ctx, tx, a, rec{subject: "member", subjectID: memberID, kind: "updated", content: content})
	})
}

const tokenTouchInterval = 5 * time.Minute

func (s *Service) MemberByToken(ctx context.Context, raw string) (Member, error) {
	h := HashSecret(raw)
	var memberID int64
	var lastUsed, expires sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT member_id, last_used_at, expires_at FROM tokens WHERE hash = ?`, h).Scan(&memberID, &lastUsed, &expires)
	if isNoRows(err) {
		return Member{}, Unauthorized()
	}
	if err != nil {
		return Member{}, err
	}
	n := now()
	if exp := parseNullTS(expires); exp != nil && !exp.After(n) {
		return Member{}, Unauthorized()
	}
	m, err := getMember(ctx, s.DB, `m.id = ?`, memberID)
	if isNoRows(err) {
		return m, Unauthorized()
	}
	if err != nil {
		return m, err
	}
	if m.Disabled {
		return m, Unauthorized()
	}
	if prev := parseNullTS(lastUsed); prev == nil || n.Sub(*prev) >= tokenTouchInterval {
		_, err = s.DB.ExecContext(ctx, `UPDATE tokens SET last_used_at = ? WHERE hash = ?`, ts(n), h)
	}
	return m, err
}

const sessionTTL = 30 * 24 * time.Hour

func (s *Service) CreateSession(ctx context.Context, memberID int64) (string, error) {
	raw := randomSecret("")
	_, err := s.DB.ExecContext(ctx, `INSERT INTO sessions (hash, member_id, expires_at) VALUES (?, ?, ?)`, HashSecret(raw), memberID, ts(now().Add(sessionTTL)))
	return raw, err
}

func (s *Service) MemberBySession(ctx context.Context, raw string) (Member, error) {
	m, err := getMember(ctx, s.DB, `m.id = (SELECT member_id FROM sessions WHERE hash = ? AND expires_at > ?)`, HashSecret(raw), ts(now()))
	if isNoRows(err) {
		return m, Unauthorized()
	}
	if err == nil && m.Disabled {
		return m, Unauthorized()
	}
	return m, err
}

func (s *Service) DeleteSession(ctx context.Context, raw string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE hash = ? OR expires_at <= ?`, HashSecret(raw), ts(now()))
	return err
}

type Identity struct {
	Issuer   string
	Provider string
	Subject  string
	Name     string
	Email    string
}

var identityCols = map[string]string{"dingtalk": "dingtalk_userid", "oidc": "oidc_sub"}

var identityLabels = map[string]string{"dingtalk": "钉钉", "oidc": "企业登录"}

func (s *Service) MemberByOIDC(ctx context.Context, issuer, subject string) (Member, error) {
	m, err := getMember(ctx, s.DB, `m.oidc_issuer = ? AND m.oidc_sub = ?`, issuer, subject)
	if isNoRows(err) || m.Disabled || (err == nil && m.Kind != "human") {
		return Member{}, Unauthorized()
	}
	return m, err
}

func (s *Service) LoginIdentity(ctx context.Context, id Identity) (Member, error) {
	if id.Provider == "oidc" {
		return s.MemberByOIDC(ctx, id.Issuer, id.Subject)
	}
	col := identityCols[id.Provider]
	var m Member
	err := s.tx(ctx, func(tx *sql.Tx) error {
		found, err := getMember(ctx, tx, `m.`+col+` = ?`, id.Subject)
		if err == nil {
			if found.Disabled {
				return Forbidden("成员已停用")
			}
			if found.Kind != "human" {
				return Forbidden("agent 不能登录网页")
			}
			if err := followName(ctx, tx, Actor{Member: found}, found, id); err != nil {
				return err
			}
			m, err = getMember(ctx, tx, `m.id = ?`, found.ID)
			return err
		}
		if !isNoRows(err) {
			return err
		}
		name, err := freeName(ctx, tx, id.Name, id.Subject, 0)
		if err != nil {
			return err
		}
		newID, err := insertMember(ctx, tx, "human", name, nil, false, id.Subject, "", id.Email)
		if err != nil {
			return err
		}
		m, err = getMember(ctx, tx, `m.id = ?`, newID)
		if err != nil {
			return err
		}
		return writeRecord(ctx, tx, Actor{Member: m}, rec{subject: "member", subjectID: newID, kind: "created", content: "通过 " + identityLabels[id.Provider] + " 首次登录"})
	})
	return m, err
}

func (s *Service) BindIdentity(ctx context.Context, a Actor, id Identity) (Member, error) {
	col, label := identityCols[id.Provider], identityLabels[id.Provider]
	if a.Kind != "human" {
		return Member{}, Forbidden("只有人可以绑定%s", label)
	}
	var m Member
	err := s.tx(ctx, func(tx *sql.Tx) error {
		cur, err := getMember(ctx, tx, `m.id = ?`, a.ID)
		if err != nil {
			return err
		}
		found, err := getMember(ctx, tx, `m.`+col+` = ?`, id.Subject)
		switch {
		case err == nil && found.ID != cur.ID:
			return Conflict("identity_taken", "这个%s身份已绑定其他成员", label)
		case err != nil && !isNoRows(err):
			return err
		case err != nil:
			bound := map[string]string{"dingtalk": cur.DingTalkUserID, "oidc": cur.OIDCSub}[id.Provider]
			if bound != "" {
				return Conflict("already_bound", "你已绑定另一个%s身份", label)
			}
			if id.Provider == "oidc" {
				_, err = tx.ExecContext(ctx, `UPDATE members SET oidc_sub = ?, oidc_issuer = ? WHERE id = ?`, id.Subject, id.Issuer, cur.ID)
			} else {
				_, err = tx.ExecContext(ctx, `UPDATE members SET `+col+` = ? WHERE id = ?`, id.Subject, cur.ID)
			}
			if err != nil {
				return err
			}
			if err := writeRecord(ctx, tx, a, rec{subject: "member", subjectID: cur.ID, kind: "updated", content: cur.Name + "：绑定" + label}); err != nil {
				return err
			}
		}
		if err := followName(ctx, tx, a, cur, id); err != nil {
			return err
		}
		m, err = getMember(ctx, tx, `m.id = ?`, cur.ID)
		return err
	})
	return m, err
}

func followName(ctx context.Context, tx *sql.Tx, a Actor, m Member, id Identity) error {
	if m.Kind != "human" || m.Disabled || cleanName(id.Name) == "" {
		return nil
	}
	name, err := freeName(ctx, tx, id.Name, id.Subject, m.ID)
	if err != nil || name == m.Name || validName(name) != nil {
		return err
	}
	taken, err := nameTaken(ctx, tx, name, m.ID)
	if err != nil || taken {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE members SET name = ? WHERE id = ?`, name, m.ID); err != nil {
		return err
	}
	return writeRecord(ctx, tx, a, rec{subject: "member", subjectID: m.ID, kind: "updated", content: "名字随" + identityLabels[id.Provider] + "更新：" + m.Name + " → " + name})
}

func cleanName(name string) string {
	return strings.TrimSpace(strings.NewReplacer(",", " ", ":", " ", "=", " ", "#", " ").Replace(name))
}

func freeName(ctx context.Context, q querier, name, subject string, except int64) (string, error) {
	name = cleanName(name)
	if name == "" {
		name = subject
	}
	taken, err := nameTaken(ctx, q, name, except)
	if err != nil || !taken {
		return name, err
	}
	suffix := subject
	if len(suffix) > 4 {
		suffix = suffix[len(suffix)-4:]
	}
	return name + "-" + suffix, nil
}

type OrgUser struct {
	Avatar string `json:"avatar,omitempty"`
	UserID string `json:"userid"`
	Name   string `json:"name"`
	Email  string `json:"email,omitempty"`
}

func (s *Service) SyncOrg(ctx context.Context, a Actor, users []OrgUser) (created, updated int, err error) {
	if !a.IsAdmin {
		return 0, 0, Forbidden("需要管理员")
	}
	err = s.tx(ctx, func(tx *sql.Tx) error {
		for _, u := range users {
			found, err := getMember(ctx, tx, `m.dingtalk_userid = ?`, u.UserID)
			if err == nil {
				changed := false
				if u.Email != "" && u.Email != found.Email {
					if _, err := tx.ExecContext(ctx, `UPDATE members SET email = ? WHERE id = ?`, u.Email, found.ID); err != nil {
						return err
					}
					changed = true
				}
				if err := followName(ctx, tx, a, found, Identity{Provider: "dingtalk", Subject: u.UserID, Name: u.Name}); err != nil {
					return err
				}
				after, err := getMember(ctx, tx, `m.id = ?`, found.ID)
				if err != nil {
					return err
				}
				if changed || after.Name != found.Name {
					updated++
				}
				continue
			}
			if !isNoRows(err) {
				return err
			}
			name, err := freeName(ctx, tx, u.Name, u.UserID, 0)
			if err != nil {
				return err
			}
			if _, err := insertMember(ctx, tx, "human", name, nil, false, u.UserID, "", u.Email); err != nil {
				return err
			}
			created++
		}
		return writeRecord(ctx, tx, a, rec{subject: "config", subjectID: 0, kind: "updated", content: fmt.Sprintf("同步钉钉通讯录：新增 %d，更新 %d", created, updated)})
	})
	return created, updated, err
}

func (s *Service) RecordConfig(ctx context.Context, a Actor, content string) error {
	return writeRecord(ctx, s.DB, a, rec{subject: "config", subjectID: 0, kind: "updated", content: content})
}
