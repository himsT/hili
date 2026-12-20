package app

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"cel.dev/cel-go/cel"
	"github.com/google/uuid"
)

type TriggerRule struct {
	ID           int64           `json:"id"`
	Name         string          `json:"name"`
	Condition    string          `json:"condition"`
	Action       string          `json:"action"`
	ActionConfig json.RawMessage `json:"action_config"`
	Enabled      bool            `json:"enabled"`
	VideoID      *int64          `json:"video_id"`
	LastFired    *time.Time      `json:"last_fired"`
	CreatedAt    time.Time       `json:"created_at"`
}

type TriggerInput struct {
	Name         string
	Condition    string
	Action       string
	ActionConfig map[string]any
	Enabled      bool
	VideoID      *int64
}

const maxTriggerRulesPerProfile = 50

type TriggerEvent struct {
	Action   string
	Comment  string
	Position float64
	Progress float64
	Active   bool
}

var (
	triggerEnvOnce sync.Once
	triggerEnv     *cel.Env
	triggerEnvErr  error
)

func triggerCELEnv() (*cel.Env, error) {
	triggerEnvOnce.Do(func() {
		triggerEnv, triggerEnvErr = cel.NewEnv(
			cel.Variable("action", cel.StringType),
			cel.Variable("active", cel.BoolType),
			cel.Variable("comment", cel.StringType),
			cel.Variable("title", cel.StringType),
			cel.Variable("author", cel.StringType),
			cel.Variable("platform", cel.StringType),
			cel.Variable("duration", cel.DoubleType),
			cel.Variable("views", cel.IntType),
			cel.Variable("likes", cel.IntType),
			cel.Variable("favorites", cel.IntType),
			cel.Variable("comments", cel.IntType),
			cel.Variable("coins", cel.IntType),
			cel.Variable("shares", cel.IntType),
			cel.Variable("position", cel.DoubleType),
			cel.Variable("progress", cel.DoubleType),
		)
	})
	return triggerEnv, triggerEnvErr
}

func compileTriggerCondition(condition string) (*cel.Ast, error) {
	env, err := triggerCELEnv()
	if err != nil {
		return nil, err
	}
	ast, issues := env.Compile(condition)
	if issues != nil && issues.Err() != nil {
		return nil, issues.Err()
	}
	if ast.OutputType() != cel.BoolType {
		return nil, errors.New("条件表达式必须返回布尔值")
	}
	return ast, nil
}

func validateTriggerInput(in *TriggerInput) (string, []byte, error) {
	in.Name = strings.TrimSpace(in.Name)
	if n := utf8.RuneCountInString(in.Name); n < 1 || n > 80 {
		return "", nil, Invalid("规则名称需为 1 到 80 个字符")
	}
	in.Condition = strings.TrimSpace(in.Condition)
	if in.Condition == "" {
		return "", nil, Invalid("请填写条件表达式")
	}
	if utf8.RuneCountInString(in.Condition) > 1000 {
		return "", nil, Invalid("条件表达式过长")
	}
	if _, err := compileTriggerCondition(in.Condition); err != nil {
		return "", nil, InvalidCode("invalid_condition", "条件编译失败："+err.Error())
	}
	if in.Action != "log" && in.Action != "notify" {
		return "", nil, Invalid("动作只能是记录日志或发送通知")
	}
	if in.ActionConfig == nil {
		in.ActionConfig = map[string]any{}
	}
	config, err := json.Marshal(in.ActionConfig)
	if err != nil {
		return "", nil, Invalid("动作配置不是有效的 JSON")
	}
	if len(config) > 4096 {
		return "", nil, Invalid("动作配置不能超过 4KB")
	}
	if in.VideoID != nil && *in.VideoID <= 0 {
		return "", nil, Invalid("稿件 ID 无效")
	}
	return in.Condition, config, nil
}

func (a *App) ListTriggerRules(ctx context.Context, accountID int64, profileID uuid.UUID) ([]TriggerRule, error) {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx,
		`SELECT id, name, condition, action, action_config, enabled, video_id, last_fired, created_at
		 FROM trigger_rules
		 WHERE profile_id = $1
		 ORDER BY created_at DESC, id DESC`, profileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TriggerRule, 0, 8)
	for rows.Next() {
		var item TriggerRule
		if err := rows.Scan(&item.ID, &item.Name, &item.Condition, &item.Action,
			&item.ActionConfig, &item.Enabled, &item.VideoID, &item.LastFired, &item.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (a *App) CreateTriggerRule(ctx context.Context, accountID int64, profileID uuid.UUID,
	in TriggerInput, ip string) (*TriggerRule, error) {
	condition, config, err := validateTriggerInput(&in)
	if err != nil {
		return nil, err
	}
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var locked int
	if err := tx.QueryRow(ctx,
		`SELECT 1 FROM profiles WHERE id = $1 FOR UPDATE`, profileID).Scan(&locked); err != nil {
		return nil, err
	}
	var count int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM trigger_rules WHERE profile_id = $1`, profileID).Scan(&count); err != nil {
		return nil, err
	}
	if count >= maxTriggerRulesPerProfile {
		return nil, Invalid("每个画像最多创建 50 条触发规则")
	}
	var rule TriggerRule
	err = tx.QueryRow(ctx,
		`INSERT INTO trigger_rules (profile_id, video_id, name, condition, action, action_config, enabled)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING id, name, condition, action, action_config, enabled, video_id, last_fired, created_at`,
		profileID, in.VideoID, in.Name, condition, in.Action, string(config), in.Enabled).
		Scan(&rule.ID, &rule.Name, &rule.Condition, &rule.Action, &rule.ActionConfig,
			&rule.Enabled, &rule.VideoID, &rule.LastFired, &rule.CreatedAt)
	if err != nil {
		return nil, err
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "trigger.create", "trigger_rule", rule.ID,
		map[string]any{"name": rule.Name, "action": rule.Action}, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &rule, nil
}

func (a *App) UpdateTriggerRule(ctx context.Context, accountID int64, profileID uuid.UUID,
	id int64, in TriggerInput, ip string) (*TriggerRule, error) {
	condition, config, err := validateTriggerInput(&in)
	if err != nil {
		return nil, err
	}
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var rule TriggerRule
	err = tx.QueryRow(ctx,
		`UPDATE trigger_rules
		 SET name = $3, condition = $4, action = $5, action_config = $6,
		     enabled = $7, video_id = $8
		 WHERE id = $1 AND profile_id = $2
		 RETURNING id, name, condition, action, action_config, enabled, video_id, last_fired, created_at`,
		id, profileID, in.Name, condition, in.Action, string(config), in.Enabled, in.VideoID).
		Scan(&rule.ID, &rule.Name, &rule.Condition, &rule.Action, &rule.ActionConfig,
			&rule.Enabled, &rule.VideoID, &rule.LastFired, &rule.CreatedAt)
	if isNoRows(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "trigger.update", "trigger_rule", rule.ID,
		map[string]any{"name": rule.Name, "action": rule.Action, "enabled": rule.Enabled}, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &rule, nil
}

func (a *App) DeleteTriggerRule(ctx context.Context, accountID int64, profileID uuid.UUID,
	id int64, ip string) error {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx,
		`DELETE FROM trigger_rules WHERE id = $1 AND profile_id = $2`, id, profileID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "trigger.delete", "trigger_rule", id,
		map[string]any{}, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// FireTriggers evaluates this profile's enabled rules on an interaction event.
// Rules only run when the action is active (e.g. like on, not unlike), have a
// one-minute cooldown through last_fired, and never break the user action.
func (a *App) FireTriggers(ctx context.Context, accountID int64, profileID uuid.UUID,
	videoID int64, event TriggerEvent) error {
	if !event.Active {
		return nil
	}
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx,
		`SELECT id, name, condition, action
		 FROM trigger_rules
		 WHERE profile_id = $1 AND enabled
		   AND (video_id IS NULL OR video_id = $2)
		   AND (last_fired IS NULL OR last_fired < now() - interval '1 minute')`,
		profileID, videoID)
	if err != nil {
		return err
	}
	type candidate struct {
		id        int64
		name      string
		condition string
		action    string
	}
	candidates := make([]candidate, 0, 4)
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.id, &c.name, &c.condition, &c.action); err != nil {
			rows.Close()
			return err
		}
		candidates = append(candidates, c)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if len(candidates) == 0 {
		return nil
	}

	var title, author, platform string
	var duration float64
	var uploaderUID int64
	if err := tx.QueryRow(ctx,
		`SELECT title, coalesce(author_name, ''), coalesce(source_platform, ''),
		        coalesce(duration_seconds, 0), uploader_uid
		 FROM videos WHERE id = $1`, videoID).
		Scan(&title, &author, &platform, &duration, &uploaderUID); err != nil {
		return err
	}
	stats, err := a.localStats(ctx, tx, videoID)
	if err != nil {
		return err
	}
	vars := map[string]any{
		"action":    event.Action,
		"active":    event.Active,
		"comment":   event.Comment,
		"title":     title,
		"author":    author,
		"platform":  platform,
		"duration":  duration,
		"views":     stats.Views,
		"likes":     stats.Likes,
		"favorites": stats.Favorites,
		"comments":  stats.Comments,
		"coins":     stats.Coins,
		"shares":    stats.Shares,
		"position":  event.Position,
		"progress":  event.Progress,
	}
	env, err := triggerCELEnv()
	if err != nil {
		return err
	}
	for _, c := range candidates {
		ast, err := compileTriggerCondition(c.condition)
		if err != nil {
			log.Printf("trigger %d condition compile: %v", c.id, err)
			continue
		}
		prg, err := env.Program(ast, cel.CostLimit(10000))
		if err != nil {
			continue
		}
		out, _, err := prg.Eval(vars)
		if err != nil {
			continue
		}
		matched, ok := out.Value().(bool)
		if !ok || !matched {
			continue
		}
		if _, err := tx.Exec(ctx,
			`UPDATE trigger_rules SET last_fired = now() WHERE id = $1`, c.id); err != nil {
			return err
		}
		detail := map[string]any{
			"rule_id": c.id, "rule_name": c.name, "event": event.Action,
		}
		if c.action == "notify" {
			videoRef := videoID
			_ = a.NotifyTx(ctx, tx, accountID, uploaderUID, "trigger", &videoRef, nil)
		} else {
			if err := a.LogTx(ctx, tx, accountID, profileID, "trigger.fire", "video", videoID,
				detail, ""); err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}
