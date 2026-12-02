package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"qracon-orienteering/server/internal/auth"
	"qracon-orienteering/server/internal/database"
	"qracon-orienteering/server/internal/demomode"
	"qracon-orienteering/server/migrations"
)

func main() {
	if err := run(); err != nil {
		slog.Error("demo fixture setup failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	confirm := flag.Bool("confirm-local-demo", false, "confirm seeding synthetic records into the isolated local demo database")
	flag.Parse()
	if !*confirm {
		return errors.New("pass --confirm-local-demo to seed the synthetic local demo")
	}
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if err := demomode.ValidateDatabaseURL(databaseURL); err != nil {
		return err
	}

	openContext, cancelOpen := context.WithTimeout(context.Background(), 10*time.Second)
	db, err := database.Open(openContext, databaseURL)
	cancelOpen()
	if err != nil {
		return err
	}
	defer db.Close()

	migrationContext, cancelMigrations := context.WithTimeout(context.Background(), time.Minute)
	if err := migrations.Apply(migrationContext, db); err != nil {
		cancelMigrations()
		return fmt.Errorf("apply local demo schema: %w", err)
	}
	cancelMigrations()

	attendeeHash, err := auth.HashPassword(demomode.AttendeePass)
	if err != nil {
		return err
	}
	workerHash, err := auth.HashPassword(demomode.WorkerPass)
	if err != nil {
		return err
	}
	seedContext, cancelSeed := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancelSeed()
	if err := seedFixtures(seedContext, db, attendeeHash, workerHash); err != nil {
		return err
	}
	slog.Info("synthetic local demo fixtures are ready")
	return nil
}

func seedFixtures(ctx context.Context, db *sql.DB, attendeeHash, workerHash string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin demo fixture transaction: %w", err)
	}
	defer tx.Rollback()

	users := []struct {
		id, ticket, passwordHash, displayName, role string
	}{
		{demomode.ParticipantID, demomode.AttendeeTicket, attendeeHash, "[試玩] 參加者", "attendee"},
		{demomode.WorkerID, demomode.WorkerTicket, workerHash, "[試玩] 工作人員", "worker"},
	}
	for _, user := range users {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO users (id, ticket_number, password_hash, display_name, avatar_id, school, role)
			VALUES ($1, $2, $3, $4, 'quantum-scout', '本機試玩沙盒', $5)
			ON CONFLICT (id) DO NOTHING`,
			user.id, user.ticket, user.passwordHash, user.displayName, user.role)
		if err != nil {
			return fmt.Errorf("insert synthetic demo user: %w", err)
		}
	}

	tasks := []struct {
		id, name, icon, description, location string
		difficulty, position                  int
	}{
		{"demo-task-01", "[試玩] 量子漫步", "atom", "在本機沙盒中體驗一筆虛構任務紀錄。", "測試區域 A", 1, 1},
		{"demo-task-02", "[試玩] 星圖連線", "circuit", "在本機沙盒中體驗第二筆虛構任務紀錄。", "測試區域 B", 2, 2},
		{"demo-task-03", "[試玩] 群島巡航", "islands", "在本機沙盒中體驗第三筆虛構任務紀錄。", "測試區域 C", 3, 3},
	}
	for _, task := range tasks {
		firstRuleID := task.id + "-first-rule"
		completeRuleID := task.id + "-complete-rule"
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO scoring_rules (id, label, points, max_per_slot, max_per_user, daily_cap, category)
			VALUES ($1, $2, 10, NULL, 1, NULL, 'physical')
			ON CONFLICT (id) DO NOTHING`, firstRuleID, task.name+" 第一階段（試玩）"); err != nil {
			return fmt.Errorf("insert synthetic first-stage rule: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO scoring_rules (id, label, points, max_per_slot, max_per_user, daily_cap, category)
			VALUES ($1, $2, 20, NULL, 1, NULL, 'physical')
			ON CONFLICT (id) DO NOTHING`, completeRuleID, task.name+" 完成階段（試玩）"); err != nil {
			return fmt.Errorf("insert synthetic completion-stage rule: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO physical_tasks (
				id, name, icon_key, description, completion_method, method_is_spoiler,
				location_label, location_detail, map_node_id, difficulty,
				first_rule_id, complete_rule_id, max_per_user, is_outdoor_gate, active,
				list_position, opens_at, closes_at
			) VALUES (
				$1, $2, $3, $4, '由試玩工作人員送出第一階段與完成階段紀錄。', FALSE,
				$5, '虛構展示地點，不代表實際場地。', NULL, $6,
				$7, $8, 1, FALSE, TRUE, $9,
				CURRENT_TIMESTAMP - INTERVAL '1 day', CURRENT_TIMESTAMP + INTERVAL '30 days'
			)
			ON CONFLICT (id) DO NOTHING`,
			task.id, task.name, task.icon, task.description, task.location, task.difficulty,
			firstRuleID, completeRuleID, task.position); err != nil {
			return fmt.Errorf("insert synthetic demo task: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO scoring_rules (id, label, points, max_per_slot, max_per_user, daily_cap, category)
		VALUES ('ask_question', '[試玩] 議程提問', 10, 1, NULL, NULL, 'web')
		ON CONFLICT (id) DO UPDATE SET
		    label = EXCLUDED.label,
		    points = EXCLUDED.points,
		    max_per_slot = EXCLUDED.max_per_slot,
		    max_per_user = EXCLUDED.max_per_user,
		    daily_cap = EXCLUDED.daily_cap,
		    category = EXCLUDED.category`); err != nil {
		return fmt.Errorf("insert synthetic question scoring rule: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO config (key, value)
		VALUES ('scoring.cutoff_at', to_jsonb('2099-12-31T23:59:59+08:00'::text))
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = CURRENT_TIMESTAMP`); err != nil {
		return fmt.Errorf("configure local demo scoring cutoff: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit demo fixture transaction: %w", err)
	}
	return nil
}
