package main

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/japanese"
	_ "modernc.org/sqlite"
	webassets "tv-carousel-launcher/web"
)

type App struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	URL        string `json:"url"`
	IconType   string `json:"icon_type"`
	IconSource string `json:"icon_source"`
	IconFile   string `json:"icon_file"`
	Enabled    bool   `json:"enabled"`
	SortOrder  int    `json:"sort_order"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

type Server struct {
	db         *sql.DB
	dataDir    string
	presetsDir string
	presets    []Preset
}

const (
	defaultPort         = "8080"
	defaultDataDir      = "/data"
	defaultPresetsDir   = "/app/presets"
	defaultUploadSizeMB = 5
)

type Preset struct {
	Name       string `json:"name"`
	URL        string `json:"url"`
	IconURL    string `json:"icon_url"`
	Category   string `json:"category"`
	Registered bool   `json:"registered,omitempty"`
}

type errorEnvelope struct {
	Error struct {
		Code    string            `json:"code"`
		Message string            `json:"message"`
		Fields  map[string]string `json:"fields,omitempty"`
	} `json:"error"`
}

func writeError(w http.ResponseWriter, status int, code, message string, fields map[string]string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	var e errorEnvelope
	e.Error.Code, e.Error.Message, e.Error.Fields = code, message, fields
	_ = json.NewEncoder(w).Encode(e)
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func uploadLimitMB() int {
	if value, err := strconv.Atoi(env("MAX_UPLOAD_SIZE_MB", strconv.Itoa(defaultUploadSizeMB))); err == nil && value > 0 {
		return value
	}
	return defaultUploadSizeMB
}

func trimFullWidth(s string) string {
	return strings.TrimSpace(strings.Trim(s, "　"))
}

func newUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func validateURL(raw string) (string, error) {
	raw = trimFullWidth(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("有効なhttpまたはhttps URLを入力してください")
	}
	return raw, nil
}

func migrate(db *sql.DB) error {
	schema := `
CREATE TABLE IF NOT EXISTS schema_migrations (
 version INTEGER PRIMARY KEY,
 applied_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS apps (
 id TEXT PRIMARY KEY,
 name TEXT NOT NULL,
 url TEXT NOT NULL UNIQUE,
 icon_type TEXT NOT NULL,
 icon_source TEXT NOT NULL,
 icon_file TEXT NOT NULL,
 enabled INTEGER NOT NULL CHECK (enabled IN (0,1)),
 sort_order INTEGER NOT NULL,
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_apps_enabled_sort_order ON apps(enabled, sort_order);
`
	if _, err := db.Exec(schema); err != nil {
		return err
	}
	_, _ = db.Exec(`INSERT OR IGNORE INTO schema_migrations(version,applied_at) VALUES(1,?)`, time.Now().UTC().Format(time.RFC3339))
	return nil
}

func (s *Server) listApps(w http.ResponseWriter, enabledOnly bool) {
	query := `SELECT id,name,url,icon_type,icon_source,icon_file,enabled,sort_order,created_at,updated_at FROM apps`
	if enabledOnly {
		query += ` WHERE enabled=1`
	}
	query += ` ORDER BY sort_order ASC`
	rows, err := s.db.Query(query)
	if err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "一覧の取得に失敗しました", nil)
		return
	}
	defer rows.Close()
	apps := make([]App, 0)
	for rows.Next() {
		var a App
		var en int
		if err := rows.Scan(&a.ID, &a.Name, &a.URL, &a.IconType, &a.IconSource, &a.IconFile, &en, &a.SortOrder, &a.CreatedAt, &a.UpdatedAt); err != nil {
			writeError(w, 500, "INTERNAL_ERROR", "一覧の取得に失敗しました", nil)
			return
		}
		a.Enabled = en == 1
		apps = append(apps, a)
	}
	if err := rows.Err(); err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "一覧の取得に失敗しました", nil)
		return
	}
	writeJSON(w, apps)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func requireMethod(w http.ResponseWriter, r *http.Request, methods ...string) bool {
	for _, method := range methods {
		if r.Method == method {
			return true
		}
	}
	w.Header().Set("Allow", strings.Join(methods, ", "))
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "許可されていないHTTPメソッドです", nil)
	return false
}

func (s *Server) findByURL(url string) (App, bool, error) {
	var a App
	var en int
	err := s.db.QueryRow(`SELECT id,name,url,icon_type,icon_source,icon_file,enabled,sort_order,created_at,updated_at FROM apps WHERE url=?`, url).
		Scan(&a.ID, &a.Name, &a.URL, &a.IconType, &a.IconSource, &a.IconFile, &en, &a.SortOrder, &a.CreatedAt, &a.UpdatedAt)
	if err == sql.ErrNoRows {
		return a, false, nil
	}
	if err != nil {
		return a, false, err
	}
	a.Enabled = en == 1
	return a, true, nil
}

func nextSortOrder(tx *sql.Tx) (int, error) {
	var n int
	err := tx.QueryRow(`SELECT COALESCE(MAX(sort_order),-1)+1 FROM apps`).Scan(&n)
	return n, err
}

func (s *Server) createApp(input map[string]any) (App, error) {
	name, _ := input["name"].(string)
	rawURL, _ := input["url"].(string)
	name = trimFullWidth(name)
	rawURL, err := validateURL(rawURL)
	if name == "" {
		return App{}, &fieldError{Code: "VALIDATION_ERROR", Message: "表示名を入力してください", Fields: map[string]string{"name": "表示名は必須です"}}
	}
	if err != nil {
		return App{}, &fieldError{Code: "VALIDATION_ERROR", Message: "入力内容を確認してください", Fields: map[string]string{"url": err.Error()}}
	}
	if _, exists, e := s.findByURL(rawURL); e != nil {
		return App{}, e
	} else if exists {
		return App{}, &duplicateError{}
	}

	iconType, _ := input["icon_type"].(string)
	if iconType == "" {
		iconType = "auto"
	}
	iconSource, _ := input["icon_source"].(string)
	enabled := true
	if v, ok := input["enabled"].(bool); ok {
		enabled = v
	}
	if v, ok := input["enabled"].(string); ok {
		enabled = strings.EqualFold(v, "true") || v == "1"
	}
	if iconType != "auto" && iconType != "url" && iconType != "upload" && iconType != "default" {
		iconType = "default"
	}

	tx, err := s.db.Begin()
	if err != nil {
		return App{}, err
	}
	defer tx.Rollback()
	var max int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(sort_order),-1)+1 FROM apps`).Scan(&max); err != nil {
		return App{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	a := App{ID: newUUID(), Name: name, URL: rawURL, IconType: iconType, IconSource: trimFullWidth(iconSource), IconFile: "", Enabled: enabled, SortOrder: max, CreatedAt: now, UpdatedAt: now}
	en := 0
	if enabled {
		en = 1
	}
	_, err = tx.Exec(`INSERT INTO apps(id,name,url,icon_type,icon_source,icon_file,enabled,sort_order,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		a.ID, a.Name, a.URL, a.IconType, a.IconSource, a.IconFile, en, a.SortOrder, a.CreatedAt, a.UpdatedAt)
	if err != nil {
		return App{}, err
	}
	if err := tx.Commit(); err != nil {
		return App{}, err
	}
	return a, nil
}

type fieldError struct {
	Code, Message string
	Fields        map[string]string
}

func (e *fieldError) Error() string { return e.Message }

type duplicateError struct{}

func (*duplicateError) Error() string { return "このURLは登録済みです" }

func (s *Server) handleApps(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.listApps(w, false)
	case http.MethodPost:
		var input map[string]any
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, 400, "VALIDATION_ERROR", "JSONが不正です", nil)
			return
		}
		a, err := s.createApp(input)
		if err != nil {
			s.handleDomainError(w, err)
			return
		}
		w.WriteHeader(http.StatusCreated)
		writeJSON(w, a)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleDomainError(w http.ResponseWriter, err error) {
	switch e := err.(type) {
	case *fieldError:
		writeError(w, 400, e.Code, e.Message, e.Fields)
	case *duplicateError:
		writeError(w, 409, "DUPLICATE_URL", e.Error(), map[string]string{"url": "このURLは登録済みです"})
	default:
		log.Printf("error: %v", err)
		writeError(w, 500, "INTERNAL_ERROR", "サーバー内部エラーです", nil)
	}
}

func (s *Server) handleApp(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/apps/")
	if id == "" {
		w.WriteHeader(404)
		return
	}
	switch r.Method {
	case http.MethodPut:
		var input map[string]any
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, 400, "VALIDATION_ERROR", "JSONが不正です", nil)
			return
		}
		current, err := s.appByID(id)
		if err != nil {
			writeError(w, 404, "NOT_FOUND", "対象が見つかりません", nil)
			return
		}
		name := trimFullWidth(valueString(input, "name", current.Name))
		rawURL := trimFullWidth(valueString(input, "url", current.URL))
		validURL, e := validateURL(rawURL)
		if e != nil {
			writeError(w, 400, "VALIDATION_ERROR", "入力内容を確認してください", map[string]string{"url": e.Error()})
			return
		}
		other, exists, _ := s.findByURL(validURL)
		if exists && other.ID != id {
			writeError(w, 409, "DUPLICATE_URL", "このURLは登録済みです", map[string]string{"url": "このURLは登録済みです"})
			return
		}
		iconType := valueString(input, "icon_type", current.IconType)
		if iconType != "auto" && iconType != "url" && iconType != "upload" && iconType != "default" {
			iconType = "default"
		}
		iconSource := valueString(input, "icon_source", current.IconSource)
		enabled := current.Enabled
		if v, ok := input["enabled"].(bool); ok {
			enabled = v
		}
		now := time.Now().UTC().Format(time.RFC3339)
		en := 0
		if enabled {
			en = 1
		}
		_, err = s.db.Exec(`UPDATE apps SET name=?,url=?,icon_type=?,icon_source=?,enabled=?,updated_at=? WHERE id=?`, name, validURL, iconType, iconSource, en, now, id)
		if err != nil {
			writeError(w, 500, "INTERNAL_ERROR", "更新に失敗しました", nil)
			return
		}
		a, _ := s.appByID(id)
		writeJSON(w, a)
	case http.MethodDelete:
		tx, err := s.db.Begin()
		if err != nil {
			writeError(w, 500, "INTERNAL_ERROR", "削除に失敗しました", nil)
			return
		}
		res, err := tx.Exec(`DELETE FROM apps WHERE id=?`, id)
		if err != nil {
			tx.Rollback()
			writeError(w, 500, "INTERNAL_ERROR", "削除に失敗しました", nil)
			return
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			tx.Rollback()
			writeError(w, 404, "NOT_FOUND", "対象が見つかりません", nil)
			return
		}
		rows, err := tx.Query(`SELECT id FROM apps ORDER BY sort_order ASC`)
		if err != nil {
			tx.Rollback()
			writeError(w, 500, "INTERNAL_ERROR", "並び順の更新に失敗しました", nil)
			return
		}
		ids := []string{}
		for rows.Next() {
			var x string
			rows.Scan(&x)
			ids = append(ids, x)
		}
		rows.Close()
		for i, x := range ids {
			tx.Exec(`UPDATE apps SET sort_order=? WHERE id=?`, i, x)
		}
		if err := tx.Commit(); err != nil {
			writeError(w, 500, "INTERNAL_ERROR", "削除に失敗しました", nil)
			return
		}
		writeJSON(w, map[string]bool{"deleted": true})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func valueString(input map[string]any, key, fallback string) string {
	if v, ok := input[key].(string); ok {
		return v
	}
	return fallback
}

func (s *Server) appByID(id string) (App, error) {
	var a App
	var en int
	err := s.db.QueryRow(`SELECT id,name,url,icon_type,icon_source,icon_file,enabled,sort_order,created_at,updated_at FROM apps WHERE id=?`, id).
		Scan(&a.ID, &a.Name, &a.URL, &a.IconType, &a.IconSource, &a.IconFile, &en, &a.SortOrder, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		return a, err
	}
	a.Enabled = en == 1
	return a, nil
}

func (s *Server) handleReorder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var input struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, 400, "VALIDATION_ERROR", "JSONが不正です", nil)
		return
	}
	var count int
	s.db.QueryRow(`SELECT COUNT(*) FROM apps`).Scan(&count)
	if len(input.IDs) != count {
		writeError(w, 400, "VALIDATION_ERROR", "件数が一致しません", nil)
		return
	}
	seen := map[string]bool{}
	tx, err := s.db.Begin()
	if err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "並び替えに失敗しました", nil)
		return
	}
	for i, id := range input.IDs {
		if seen[id] {
			tx.Rollback()
			writeError(w, 400, "VALIDATION_ERROR", "重複したIDがあります", nil)
			return
		}
		seen[id] = true
		res, e := tx.Exec(`UPDATE apps SET sort_order=? WHERE id=?`, i, id)
		if e != nil {
			tx.Rollback()
			writeError(w, 500, "INTERNAL_ERROR", "並び替えに失敗しました", nil)
			return
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			tx.Rollback()
			writeError(w, 400, "VALIDATION_ERROR", "不明なIDが含まれています", nil)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "並び替えに失敗しました", nil)
		return
	}
	writeJSON(w, map[string]bool{"reordered": true})
}

func (s *Server) loadPresets() error {
	b, err := os.ReadFile(filepath.Join(s.presetsDir, "presets.json"))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, &s.presets)
}

func (s *Server) handlePresets(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	out := make([]Preset, 0, len(s.presets))
	for _, p := range s.presets {
		p.Registered = false
		if _, ok, _ := s.findByURL(p.URL); ok {
			p.Registered = true
		}
		out = append(out, p)
	}
	writeJSON(w, out)
}

func (s *Server) handlePresetCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var input struct {
		URLs []string `json:"urls"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, 400, "VALIDATION_ERROR", "JSONが不正です", nil)
		return
	}
	added, duplicate := 0, 0
	for _, pURL := range input.URLs {
		var preset *Preset
		for i := range s.presets {
			if s.presets[i].URL == pURL {
				preset = &s.presets[i]
				break
			}
		}
		if preset == nil {
			duplicate++
			continue
		}
		_, err := s.createApp(map[string]any{"name": preset.Name, "url": preset.URL, "icon_type": "auto", "icon_source": "", "enabled": true})
		if _, ok := err.(*duplicateError); ok {
			duplicate++
		} else if err != nil {
			continue
		} else {
			added++
		}
	}
	writeJSON(w, map[string]int{"added": added, "duplicate": duplicate})
}

func (s *Server) handleCSVTemplate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="launcher-template.csv"`)
	_, _ = w.Write(append([]byte{0xef, 0xbb, 0xbf}, []byte("name,url,icon_url,enabled\r\nTVer ライブ,https://tver.jp/live,,true\r\n")...))
}

func (s *Server) handleCSVImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	maxMB := uploadLimitMB()
	r.Body = http.MaxBytesReader(w, r.Body, int64(maxMB)*1024*1024)
	if err := r.ParseMultipartForm(int64(maxMB) * 1024 * 1024); err != nil {
		writeError(w, 413, "UPLOAD_TOO_LARGE", "ファイルサイズが上限を超えています", nil)
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, 400, "VALIDATION_ERROR", "CSVファイルを選択してください", nil)
		return
	}
	defer file.Close()
	raw, err := io.ReadAll(file)
	if err != nil {
		writeError(w, 400, "VALIDATION_ERROR", "CSVを読み込めませんでした", nil)
		return
	}
	var text []byte
	if len(raw) >= 3 && bytes.Equal(raw[:3], []byte{0xef, 0xbb, 0xbf}) {
		raw = raw[3:]
	}
	if utf8.Valid(raw) {
		text = raw
	} else {
		decoded, e := japanese.ShiftJIS.NewDecoder().Bytes(raw)
		if e != nil {
			writeError(w, 400, "VALIDATION_ERROR", "文字コードを判定できません", nil)
			return
		}
		text = decoded
	}
	reader := csv.NewReader(bytes.NewReader(text))
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		writeError(w, 400, "VALIDATION_ERROR", "CSV形式が不正です", nil)
		return
	}
	if len(records) == 0 {
		writeError(w, 400, "VALIDATION_ERROR", "CSVが空です", nil)
		return
	}
	headers := map[string]int{}
	for i, h := range records[0] {
		headers[strings.ToLower(strings.TrimSpace(h))] = i
	}
	if _, ok := headers["name"]; !ok {
		writeError(w, 400, "VALIDATION_ERROR", "nameヘッダーが必要です", nil)
		return
	}
	if _, ok := headers["url"]; !ok {
		writeError(w, 400, "VALIDATION_ERROR", "urlヘッダーが必要です", nil)
		return
	}
	added, duplicate, errorCount := 0, 0, 0
	details := make([]map[string]any, 0)
	csvSeen := map[string]bool{}
	for i, row := range records[1:] {
		line := i + 2
		get := func(key string) string {
			if p, ok := headers[key]; ok && p < len(row) {
				return row[p]
			}
			return ""
		}
		name := trimFullWidth(get("name"))
		rawURL := trimFullWidth(get("url"))
		if name == "" || rawURL == "" {
			errorCount++
			details = append(details, map[string]any{"row": line, "code": "REQUIRED", "message": "nameまたはurlが空です"})
			continue
		}
		valid, e := validateURL(rawURL)
		if e != nil {
			errorCount++
			details = append(details, map[string]any{"row": line, "code": "INVALID_URL", "message": "URLが不正です"})
			continue
		}
		if csvSeen[valid] {
			duplicate++
			details = append(details, map[string]any{"row": line, "code": "DUPLICATE_URL", "message": "CSV内で重複しています"})
			continue
		}
		csvSeen[valid] = true
		iconURL := trimFullWidth(get("icon_url"))
		iconType := "auto"
		if iconURL != "" {
			iconType = "url"
		}
		enabled := true
		if v := trimFullWidth(get("enabled")); v != "" {
			enabled = strings.EqualFold(v, "true") || v == "1"
		}
		_, e = s.createApp(map[string]any{"name": name, "url": valid, "icon_type": iconType, "icon_source": iconURL, "enabled": enabled})
		if _, ok := e.(*duplicateError); ok {
			duplicate++
			details = append(details, map[string]any{"row": line, "code": "DUPLICATE_URL", "message": "登録済みです"})
		} else if e != nil {
			errorCount++
			details = append(details, map[string]any{"row": line, "code": "VALIDATION_ERROR", "message": "登録できませんでした"})
		} else {
			added++
		}
	}
	writeJSON(w, map[string]any{"added": added, "duplicate": duplicate, "error": errorCount, "details": details})
}

func (s *Server) handleBackup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	apps := make([]map[string]any, 0)
	rows, err := s.db.Query(`SELECT id,name,url,icon_type,icon_source,icon_file,enabled,sort_order,created_at,updated_at FROM apps ORDER BY sort_order ASC`)
	if err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "バックアップを作成できません", nil)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var a App
		var en int
		if err := rows.Scan(&a.ID, &a.Name, &a.URL, &a.IconType, &a.IconSource, &a.IconFile, &en, &a.SortOrder, &a.CreatedAt, &a.UpdatedAt); err != nil {
			continue
		}
		a.Enabled = en == 1
		apps = append(apps, map[string]any{"id": a.ID, "name": a.Name, "url": a.URL, "icon": map[string]string{"type": a.IconType, "source": a.IconSource, "file": a.IconFile}, "enabled": a.Enabled, "sort_order": a.SortOrder, "created_at": a.CreatedAt, "updated_at": a.UpdatedAt})
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="launcher-backup.json"`)
	_ = json.NewEncoder(w).Encode(map[string]any{"schema_version": 1, "exported_at": time.Now().UTC().Format(time.RFC3339), "apps": apps})
}

var allowedIconTypes = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".gif": true, ".ico": true}

func (s *Server) handleIconUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	maxMB := uploadLimitMB()
	r.Body = http.MaxBytesReader(w, r.Body, int64(maxMB)*1024*1024)
	if err := r.ParseMultipartForm(int64(maxMB) * 1024 * 1024); err != nil {
		writeError(w, 413, "UPLOAD_TOO_LARGE", "ファイルサイズが上限を超えています", nil)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, 400, "VALIDATION_ERROR", "画像ファイルを選択してください", nil)
		return
	}
	defer file.Close()
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if !allowedIconTypes[ext] {
		writeError(w, 415, "UNSUPPORTED_MEDIA_TYPE", "許可された画像形式ではありません", nil)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(file, int64(maxMB)*1024*1024+1))
	if err != nil {
		writeError(w, 400, "VALIDATION_ERROR", "アップロードを読み込めません", nil)
		return
	}
	if len(raw) > maxMB*1024*1024 {
		writeError(w, 413, "UPLOAD_TOO_LARGE", "ファイルサイズが上限を超えています", nil)
		return
	}
	if !validMagic(raw, ext) {
		writeError(w, 415, "UNSUPPORTED_MEDIA_TYPE", "ファイル内容が拡張子と一致しません", nil)
		return
	}
	os.MkdirAll(filepath.Join(s.dataDir, "icons"), 0755)
	name := newUUID() + ext
	if err := os.WriteFile(filepath.Join(s.dataDir, "icons", name), raw, 0644); err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "アイコンを保存できません", nil)
		return
	}
	writeJSON(w, map[string]string{"filename": name, "url": "/api/icons/" + name})
}

func validMagic(raw []byte, ext string) bool {
	if len(raw) < 8 {
		return false
	}
	switch ext {
	case ".png":
		return bytes.HasPrefix(raw, []byte("\x89PNG\r\n\x1a\n"))
	case ".jpg", ".jpeg":
		return raw[0] == 0xff && raw[1] == 0xd8 && raw[2] == 0xff
	case ".gif":
		return bytes.HasPrefix(raw, []byte("GIF87a")) || bytes.HasPrefix(raw, []byte("GIF89a"))
	case ".webp":
		return len(raw) >= 12 && bytes.Equal(raw[:4], []byte("RIFF")) && bytes.Equal(raw[8:12], []byte("WEBP"))
	case ".ico":
		return raw[0] == 0 && raw[1] == 0 && raw[2] == 1 && raw[3] == 0
	}
	return false
}

func (s *Server) handleIcon(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(strings.TrimPrefix(r.URL.Path, "/api/icons/"))
	if name == "" || name == "default.svg" {
		writeDefaultIcon(w)
		return
	}
	path := filepath.Join(s.dataDir, "icons", name)
	if !isSafeIconName(name) || filepath.Clean(path) != path {
		writeDefaultIcon(w)
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		writeDefaultIcon(w)
		return
	}
	ext := strings.ToLower(filepath.Ext(name))
	types := map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp", ".gif": "image/gif", ".ico": "image/x-icon"}
	w.Header().Set("Content-Type", types[ext])
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(raw)
}

func isSafeIconName(name string) bool {
	if name == "." || name == "" || strings.Contains(name, "/") || strings.Contains(name, "\\") {
		return false
	}
	return strings.HasPrefix(name, "") && strings.IndexByte(name, 0) < 0
}
func writeDefaultIcon(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = io.WriteString(w, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128"><rect width="128" height="128" rx="24" fill="#263238"/><circle cx="64" cy="64" r="28" fill="#90caf9"/><rect x="57" y="36" width="14" height="56" rx="7" fill="#263238"/></svg>`)
}

func (s *Server) handleRefreshIcon(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/apps/"), "/refresh-icon")
	a, err := s.appByID(id)
	if err != nil {
		writeError(w, 404, "NOT_FOUND", "対象が見つかりません", nil)
		return
	}
	if a.IconType != "auto" {
		writeJSON(w, map[string]any{"refreshed": false, "message": "自動アイコン以外は再取得対象外です"})
		return
	}
	writeJSON(w, map[string]bool{"refreshed": true})
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "OK")
	})
	mux.HandleFunc("/api/launcher", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			s.listApps(w, true)
		} else {
			requireMethod(w, r, http.MethodGet)
		}
	})
	mux.HandleFunc("/api/apps", s.handleApps)
	mux.HandleFunc("/api/apps/reorder", s.handleReorder)
	mux.HandleFunc("/api/apps/from-presets", s.handlePresetCreate)
	mux.HandleFunc("/api/apps/import-csv", s.handleCSVImport)
	mux.HandleFunc("/api/apps/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/refresh-icon") {
			s.handleRefreshIcon(w, r)
			return
		}
		s.handleApp(w, r)
	})
	mux.HandleFunc("/api/presets", s.handlePresets)
	mux.HandleFunc("/api/csv/template", s.handleCSVTemplate)
	mux.HandleFunc("/api/backup", s.handleBackup)
	mux.HandleFunc("/api/icons/upload", s.handleIconUpload)
	mux.HandleFunc("/api/icons/", s.handleIcon)
	mux.Handle("/launcher/", http.StripPrefix("/launcher/", webassets.Handler("launcher")))
	mux.Handle("/admin/", http.StripPrefix("/admin/", webassets.Handler("admin")))
	mux.Handle("/shared/", http.StripPrefix("/shared/", webassets.Handler("shared")))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			raw, err := webassets.ReadFile("launcher/index.html")
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(raw)
			return
		}
		http.NotFound(w, r)
	})
	return mux
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--healthcheck" {
		port := env("PORT", defaultPort)
		resp, err := http.Get("http://127.0.0.1:" + port + "/healthz")
		if err != nil {
			os.Exit(1)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 {
			os.Exit(1)
		}
		os.Exit(0)
	}
	port := env("PORT", defaultPort)
	dataDir := env("DATA_DIR", defaultDataDir)
	presetsDir := env("PRESETS_DIR", defaultPresetsDir)
	if err := os.MkdirAll(filepath.Join(dataDir, "icons"), 0755); err != nil {
		log.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(dataDir, "launcher.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(db); err != nil {
		log.Fatal(err)
	}
	s := &Server{db: db, dataDir: dataDir, presetsDir: presetsDir}
	if err := s.loadPresets(); err != nil {
		log.Printf("preset load warning: %v", err)
	}
	srv := &http.Server{Addr: ":" + port, Handler: s.routes(), ReadHeaderTimeout: 10 * time.Second}
	log.Printf("tv-carousel-launcher listening on %s", srv.Addr)
	log.Fatal(srv.ListenAndServe())
}
