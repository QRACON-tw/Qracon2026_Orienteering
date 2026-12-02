package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"qracon-orienteering/server/internal/auth"
	"qracon-orienteering/server/internal/badges"
	"qracon-orienteering/server/internal/database"
	"qracon-orienteering/server/internal/profile"
)

const (
	maxInputBytes = 64 << 20
	maxRows       = 5000
	maxTicketSize = 128
)

type attendee struct {
	ticketNumber string
	password     string
	displayName  string
	school       sql.NullString
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	flags := flag.NewFlagSet("import-attendees", flag.ContinueOnError)
	inputPath := flags.String("input", "", "KKTIX CSV 檔案路徑")
	ticketColumn := flags.String("ticket-column", "", "CSV 票號欄位標題")
	orderColumn := flags.String("order-column", "", "CSV 訂單編號欄位標題")
	nameColumn := flags.String("name-column", "", "CSV 顯示名稱欄位標題（選填）")
	schoolColumn := flags.String("school-column", "", "CSV 學校欄位標題（選填）")
	apply := flags.Bool("apply", false, "將帳號寫入 DATABASE_URL 指向的資料庫；預設只驗證 CSV")
	rowLimit := flags.Int("max-rows", 1000, "最多接受的資料列數（1–5000）")
	if err := flags.Parse(os.Args[1:]); err != nil {
		return errors.New("無法讀取匯入參數")
	}
	ticketHeader := strings.TrimSpace(*ticketColumn)
	orderHeader := strings.TrimSpace(*orderColumn)
	nameHeader := strings.TrimSpace(*nameColumn)
	schoolHeader := strings.TrimSpace(*schoolColumn)
	if flags.NArg() != 0 || *inputPath == "" || ticketHeader == "" || orderHeader == "" {
		return errors.New("必須提供 --input、--ticket-column、--order-column；欄位標題須對應實際匯出檔")
	}
	if *rowLimit < 1 || *rowLimit > maxRows {
		return fmt.Errorf("--max-rows 必須介於 1 至 %d", maxRows)
	}

	input, err := os.Open(*inputPath)
	if err != nil {
		return errors.New("無法開啟匯入檔")
	}
	info, err := input.Stat()
	if err != nil {
		_ = input.Close()
		return errors.New("無法讀取匯入檔資訊")
	}
	if info.Size() > maxInputBytes {
		_ = input.Close()
		return errors.New("匯入檔超過 64 MiB 上限")
	}
	limitedInput := &io.LimitedReader{R: input, N: maxInputBytes + 1}
	records, err := readAttendees(limitedInput, ticketHeader, orderHeader, nameHeader, schoolHeader, *rowLimit)
	closeErr := input.Close()
	if err != nil {
		return err
	}
	if limitedInput.N == 0 {
		return errors.New("匯入檔超過 64 MiB 上限")
	}
	if closeErr != nil {
		return errors.New("無法完整讀取匯入檔")
	}
	if !*apply {
		fmt.Printf("CSV 驗證完成：%d 筆；沒有連線資料庫或寫入資料。加上 --apply 才會匯入。\n", len(records))
		return nil
	}

	for i := range records {
		hash, err := auth.HashPassword(records[i].password)
		if err != nil {
			return errors.New("無法建立密碼雜湊；尚未連線資料庫")
		}
		records[i].password = hash
	}

	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return errors.New("--apply 需要設定 DATABASE_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		return errors.New("無法連線匯入資料庫；請確認 DATABASE_URL 與服務狀態")
	}
	defer db.Close()

	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return errors.New("無法開始匯入交易")
	}
	defer func() { _ = tx.Rollback() }()
	for _, record := range records {
		userID, err := newUserID()
		if err != nil {
			return errors.New("無法建立參加者識別碼；匯入已回復")
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO users
				(id, ticket_number, password_hash, display_name, avatar_id, school, status, role)
			VALUES ($1, $2, $3, $4, $5, $6, 'active', 'attendee')`,
			userID, record.ticketNumber, record.password, record.displayName, profile.DefaultAvatarID, record.school,
		)
		if err != nil {
			return errors.New("匯入失敗且已回復；可能有重複票號或資料庫限制衝突，未輸出名單內容")
		}
		badgeCreated := false
		for attempt := 0; attempt < 8; attempt++ {
			token, err := badges.NewToken()
			if err != nil {
				return errors.New("無法建立 NFC 徽章 token；匯入已回復")
			}
			result, err := tx.ExecContext(ctx, `
				INSERT INTO badges (user_id, token)
				VALUES ($1, $2)
				ON CONFLICT (token) DO NOTHING`, userID, token)
			if err != nil {
				return errors.New("無法建立 NFC 徽章資料；匯入已回復")
			}
			rowsAffected, err := result.RowsAffected()
			if err != nil {
				return errors.New("無法確認 NFC 徽章資料；匯入已回復")
			}
			if rowsAffected == 1 {
				badgeCreated = true
				break
			}
		}
		if !badgeCreated {
			return errors.New("無法配置唯一 NFC 徽章 token；匯入已回復")
		}
	}
	if err := tx.Commit(); err != nil {
		return errors.New("匯入交易未能確認；請查詢資料庫狀態後再重試")
	}
	fmt.Printf("參加者帳號匯入完成：%d 筆。\n", len(records))
	return nil
}

func readAttendees(input io.Reader, ticketHeader, orderHeader, nameHeader, schoolHeader string, limit int) ([]attendee, error) {
	ticketHeader = strings.TrimSpace(ticketHeader)
	orderHeader = strings.TrimSpace(orderHeader)
	nameHeader = strings.TrimSpace(nameHeader)
	schoolHeader = strings.TrimSpace(schoolHeader)
	if ticketHeader == "" || orderHeader == "" {
		return nil, errors.New("票號與訂單編號欄位標題不可空白")
	}
	reader := csv.NewReader(input)
	reader.FieldsPerRecord = -1
	reader.ReuseRecord = false
	header, err := reader.Read()
	if err != nil {
		return nil, errors.New("匯入檔缺少有效 CSV 標題列")
	}
	if len(header) == 0 {
		return nil, errors.New("CSV 標題列不可空白")
	}
	header[0] = strings.TrimPrefix(header[0], "\uFEFF")
	indices := make(map[string]int, len(header))
	for i, value := range header {
		key := strings.TrimSpace(value)
		if key == "" {
			return nil, errors.New("CSV 標題列含空白欄名")
		}
		if _, exists := indices[key]; exists {
			return nil, errors.New("CSV 標題列含重複欄名")
		}
		indices[key] = i
	}
	reader.FieldsPerRecord = len(header)
	ticketIndex, ok := indices[ticketHeader]
	if !ok {
		return nil, errors.New("找不到指定的票號欄位")
	}
	orderIndex, ok := indices[orderHeader]
	if !ok {
		return nil, errors.New("找不到指定的訂單編號欄位")
	}
	nameIndex, hasName := indices[nameHeader]
	if nameHeader != "" && !hasName {
		return nil, errors.New("找不到指定的顯示名稱欄位")
	}
	schoolIndex, hasSchool := indices[schoolHeader]
	if schoolHeader != "" && !hasSchool {
		return nil, errors.New("找不到指定的學校欄位")
	}

	selectedColumns := []struct {
		name  string
		index int
	}{
		{name: "票號", index: ticketIndex},
		{name: "訂單編號", index: orderIndex},
	}
	if hasName {
		selectedColumns = append(selectedColumns, struct {
			name  string
			index int
		}{name: "顯示名稱", index: nameIndex})
	}
	if hasSchool {
		selectedColumns = append(selectedColumns, struct {
			name  string
			index int
		}{name: "學校", index: schoolIndex})
	}
	usedIndices := make(map[int]string, len(selectedColumns))
	for _, column := range selectedColumns {
		if previous, exists := usedIndices[column.index]; exists {
			return nil, fmt.Errorf("指定欄位衝突：%s 與 %s 指向相同 CSV 欄位", previous, column.name)
		}
		usedIndices[column.index] = column.name
	}

	attendees := make([]attendee, 0)
	tickets := make(map[string]struct{})
	for rowNumber := 2; ; rowNumber++ {
		row, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if errors.Is(err, csv.ErrFieldCount) {
				return nil, fmt.Errorf("CSV 第 %d 列欄位數與標題列不符", rowNumber)
			}
			return nil, fmt.Errorf("CSV 第 %d 列格式錯誤", rowNumber)
		}
		if len(attendees) >= limit {
			return nil, fmt.Errorf("資料列超過設定上限 %d", limit)
		}
		maxIndex := max(ticketIndex, orderIndex)
		if hasName {
			maxIndex = max(maxIndex, nameIndex)
		}
		if hasSchool {
			maxIndex = max(maxIndex, schoolIndex)
		}
		if len(row) <= maxIndex {
			return nil, fmt.Errorf("CSV 第 %d 列缺少必要欄位", rowNumber)
		}
		ticket := strings.TrimSpace(row[ticketIndex])
		if ticket == "" || len(ticket) > maxTicketSize {
			return nil, fmt.Errorf("CSV 第 %d 列票號空白或長度不符", rowNumber)
		}
		if _, exists := tickets[ticket]; exists {
			return nil, fmt.Errorf("CSV 第 %d 列票號重複；未輸出名單內容", rowNumber)
		}
		tickets[ticket] = struct{}{}

		order := []rune(strings.TrimSpace(row[orderIndex]))
		if len(order) < 8 {
			return nil, fmt.Errorf("CSV 第 %d 列訂單編號不足八碼", rowNumber)
		}
		password := string(order[len(order)-8:])
		if len(password) != 8 {
			return nil, fmt.Errorf("CSV 第 %d 列訂單末八碼不是八個單位元組字元", rowNumber)
		}

		name := "冒險者"
		if hasName && strings.TrimSpace(row[nameIndex]) != "" {
			name = strings.TrimSpace(row[nameIndex])
		}
		var school sql.NullString
		if hasSchool {
			value := strings.TrimSpace(row[schoolIndex])
			school = sql.NullString{String: value, Valid: value != ""}
		}
		attendees = append(attendees, attendee{
			ticketNumber: ticket,
			password:     password,
			displayName:  name,
			school:       school,
		})
	}
	if len(attendees) == 0 {
		return nil, errors.New("CSV 沒有參加者資料列")
	}
	return attendees, nil
}

func newUserID() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", errors.New("random source unavailable")
	}
	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", value[0:4], value[4:6], value[6:8], value[8:10], value[10:16]), nil
}
