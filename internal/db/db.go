// Package db は library.db(SQLite)へのアクセスを提供する。
//
// Videos / RootFolders / Settings の3テーブルの定義は変更しない。新規の情報(サイズ・長さ・
// 解像度など)は VideoMeta テーブルに追加のみで保持し、既存テーブルのスキーマ変更は行わない。
package db

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite" // 純 Go の SQLite ドライバ(CGO 不要)
)

// Store は library.db への接続。
type Store struct {
	db *sql.DB
}

// Video は Videos テーブルと VideoMeta テーブルを結合した1行。
// 時刻は UTC の RFC3339 形式で持つ。
type Video struct {
	Path           string  `json:"path"`
	Watched        bool    `json:"watched"`
	LastPlayedAt   string  `json:"lastPlayedAt"`
	LastPositionMs int64   `json:"lastPositionMs"`
	AddedAt        string  `json:"addedAt"`
	SizeBytes      int64   `json:"sizeBytes"`
	ModifiedAt     string  `json:"modifiedAt"`
	DurationMs     int64   `json:"durationMs"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Fps            float64 `json:"fps"`
	Probed         bool    `json:"probed"`
}

// ScannedFile はスキャンで見つかったファイル。
type ScannedFile struct {
	Path       string
	SizeBytes  int64
	ModifiedAt time.Time
}

// Open は dataDir\library.db を開く(無ければ作る)。
func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data folder: %w", err)
	}
	p := filepath.ToSlash(filepath.Join(dataDir, "library.db"))
	// busy_timeout: バックグラウンドのメタデータ書き込みと UI 側の読み書きが衝突しても待つ。
	// _txlock=immediate: トランザクション(スキャン結果の反映)は、開始時に書き込みの権利を取る。
	// 既定(deferred)だと、先に読んでから書くときに、他の接続が書き込み中だと、待たずにすぐ
	// database is locked (SQLITE_BUSY) になる(読み取り中の接続は、busy_timeout で待てない仕様のため)。
	dsn := "file:" + p + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(0)&_txlock=immediate"
	d, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	// SQLite は書き込みが直列。接続数を絞って SQLITE_BUSY を起きにくくする。
	d.SetMaxOpenConns(2)
	s := &Store{db: d}
	if err := s.migrate(); err != nil {
		_ = d.Close()
		return nil, err
	}
	return s, nil
}

// Close は接続を閉じる。
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	const schema = `
CREATE TABLE IF NOT EXISTS Videos (
    Path TEXT PRIMARY KEY,
    Watched INTEGER NOT NULL DEFAULT 0,
    LastPositionMs INTEGER NOT NULL DEFAULT 0,
    LastPlayedAt TEXT NULL,
    AddedAt TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS RootFolders (
    Path TEXT PRIMARY KEY
);
CREATE TABLE IF NOT EXISTS Settings (
    Key TEXT PRIMARY KEY,
    Value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS VideoMeta (
    Path TEXT PRIMARY KEY,
    SizeBytes INTEGER NOT NULL DEFAULT 0,
    ModifiedAt TEXT NULL,
    DurationMs INTEGER NOT NULL DEFAULT 0,
    Width INTEGER NOT NULL DEFAULT 0,
    Height INTEGER NOT NULL DEFAULT 0,
    Fps REAL NOT NULL DEFAULT 0,
    Probed INTEGER NOT NULL DEFAULT 0
);`
	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("initialize schema: %w", err)
	}
	return nil
}

func nowUTC() string { return time.Now().UTC().Format(time.RFC3339Nano) }

// ---- Videos ----

// ListVideos は全動画をパス順で返す。
func (s *Store) ListVideos() ([]Video, error) {
	rows, err := s.db.Query(`
SELECT v.Path, v.Watched, v.LastPlayedAt, v.LastPositionMs, v.AddedAt,
       COALESCE(m.SizeBytes,0), m.ModifiedAt, COALESCE(m.DurationMs,0),
       COALESCE(m.Width,0), COALESCE(m.Height,0), COALESCE(m.Fps,0), COALESCE(m.Probed,0)
FROM Videos v LEFT JOIN VideoMeta m ON m.Path = v.Path
ORDER BY v.Path`)
	if err != nil {
		return nil, fmt.Errorf("list videos: %w", err)
	}
	defer rows.Close()

	out := make([]Video, 0, 8192)
	for rows.Next() {
		var v Video
		var watched, probed int64
		var played, modified sql.NullString
		if err := rows.Scan(&v.Path, &watched, &played, &v.LastPositionMs, &v.AddedAt,
			&v.SizeBytes, &modified, &v.DurationMs, &v.Width, &v.Height, &v.Fps, &probed); err != nil {
			return nil, fmt.Errorf("read video row: %w", err)
		}
		v.Watched = watched != 0
		v.LastPlayedAt = played.String
		v.ModifiedAt = modified.String
		v.Probed = probed != 0
		out = append(out, v)
	}
	return out, rows.Err()
}

// GetVideo は1件を返す。無ければ (nil, nil)。
func (s *Store) GetVideo(path string) (*Video, error) {
	var v Video
	var watched, probed int64
	var played, modified sql.NullString
	err := s.db.QueryRow(`
SELECT v.Path, v.Watched, v.LastPlayedAt, v.LastPositionMs, v.AddedAt,
       COALESCE(m.SizeBytes,0), m.ModifiedAt, COALESCE(m.DurationMs,0),
       COALESCE(m.Width,0), COALESCE(m.Height,0), COALESCE(m.Fps,0), COALESCE(m.Probed,0)
FROM Videos v LEFT JOIN VideoMeta m ON m.Path = v.Path WHERE v.Path = ?`, path).
		Scan(&v.Path, &watched, &played, &v.LastPositionMs, &v.AddedAt,
			&v.SizeBytes, &modified, &v.DurationMs, &v.Width, &v.Height, &v.Fps, &probed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v.Watched = watched != 0
	v.LastPlayedAt = played.String
	v.ModifiedAt = modified.String
	v.Probed = probed != 0
	return &v, nil
}

// ApplyScan はスキャン結果を1トランザクションで反映する。
// 未登録は追加(既存の視聴状態は保持)、サイズ・更新日時が変わったものは Probed を 0 に戻す。
// 見つからなかった動画は Videos / VideoMeta から削除する。
// 戻り値は (追加件数, 削除件数)。
func (s *Store) ApplyScan(files []ScannedFile) (added, removed int, err error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	added, err = upsertFiles(tx, files)
	if err != nil {
		return 0, 0, err
	}

	// 見つからなかった動画を削除する。
	found := make(map[string]struct{}, len(files))
	for _, f := range files {
		found[f.Path] = struct{}{}
	}
	all, err := allPaths(tx)
	if err != nil {
		return 0, 0, err
	}
	var missing []string
	for _, p := range all {
		if _, ok := found[p]; !ok {
			missing = append(missing, p)
		}
	}
	if err = deleteVideos(tx, missing); err != nil {
		return 0, 0, err
	}
	removed = len(missing)

	err = tx.Commit()
	return added, removed, err
}

// knownFile は、DB に登録済みの動画の、サイズと更新日時(スキャンで変更の有無を比べる用)。
type knownFile struct {
	hasMeta    bool
	sizeBytes  int64
	modifiedAt sql.NullString
}

// loadKnownFiles は、登録済みの全動画のサイズ・更新日時を、1回の SELECT で読む(キーは Path そのまま)。
// ファイルごとに問い合わせると、動画の数だけ往復が増えるため。
func loadKnownFiles(tx *sql.Tx) (map[string]knownFile, error) {
	rows, err := tx.Query(`
SELECT v.Path, m.Path IS NOT NULL, COALESCE(m.SizeBytes, 0), m.ModifiedAt
FROM Videos v LEFT JOIN VideoMeta m ON m.Path = v.Path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	known := map[string]knownFile{}
	for rows.Next() {
		var p string
		var k knownFile
		if err := rows.Scan(&p, &k.hasMeta, &k.sizeBytes, &k.modifiedAt); err != nil {
			return nil, err
		}
		known[p] = k
	}
	return known, rows.Err()
}

// upsertFiles は、未登録の動画を追加し(既存の視聴状態は保持)、サイズ・更新日時を保存する。
// サイズ・更新日時が変わったものは、Probed を 0 に戻す(再取得の対象にする)。追加した件数を返す。
// 登録済みで、サイズ・更新日時が同じものは書き込まない(毎回の全件書き込みを避けるため)。
func upsertFiles(tx *sql.Tx, files []ScannedFile) (added int, err error) {
	known, err := loadKnownFiles(tx)
	if err != nil {
		return 0, fmt.Errorf("read known videos: %w", err)
	}
	insVideo, err := tx.Prepare(`INSERT OR IGNORE INTO Videos (Path, Watched, LastPositionMs, LastPlayedAt, AddedAt) VALUES (?, 0, 0, NULL, ?)`)
	if err != nil {
		return 0, err
	}
	defer insVideo.Close()
	upMeta, err := tx.Prepare(`
INSERT INTO VideoMeta (Path, SizeBytes, ModifiedAt) VALUES (?, ?, ?)
ON CONFLICT(Path) DO UPDATE SET
    Probed = CASE WHEN VideoMeta.SizeBytes <> excluded.SizeBytes OR VideoMeta.ModifiedAt IS NOT excluded.ModifiedAt THEN 0 ELSE VideoMeta.Probed END,
    SizeBytes = excluded.SizeBytes,
    ModifiedAt = excluded.ModifiedAt`)
	if err != nil {
		return 0, err
	}
	defer upMeta.Close()

	now := nowUTC()
	for _, f := range files {
		modified := f.ModifiedAt.UTC().Format(time.RFC3339Nano)
		k, registered := known[f.Path]
		if !registered {
			res, e := insVideo.Exec(f.Path, now)
			if e != nil {
				return 0, fmt.Errorf("add video (%s): %w", f.Path, e)
			}
			if n, _ := res.RowsAffected(); n > 0 {
				added++
			}
		}
		// メタ情報の行が無い・サイズが違う・更新日時が違う(NULL を含む)ときだけ書く。
		if registered && k.hasMeta && k.sizeBytes == f.SizeBytes && k.modifiedAt.Valid && k.modifiedAt.String == modified {
			continue
		}
		if _, e := upMeta.Exec(f.Path, f.SizeBytes, modified); e != nil {
			return 0, fmt.Errorf("save file info (%s): %w", f.Path, e)
		}
	}
	return added, nil
}

func allPaths(tx *sql.Tx) ([]string, error) {
	rows, err := tx.Query(`SELECT Path FROM Videos`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// deleteVideos は Videos と VideoMeta から、指定の動画を削除する。あわせて、孤立した VideoMeta
// (外部要因で Videos 側だけ削除された場合などに残る分)も掃除する。
func deleteVideos(tx *sql.Tx, paths []string) error {
	for _, p := range paths {
		if _, err := tx.Exec(`DELETE FROM Videos WHERE Path = ?`, p); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM VideoMeta WHERE Path = ?`, p); err != nil {
			return err
		}
	}
	_, err := tx.Exec(`DELETE FROM VideoMeta WHERE Path NOT IN (SELECT Path FROM Videos)`)
	return err
}

// sepPrefix は dir の配下を表す接頭辞(末尾の区切りは1つに揃える)。大文字小文字は区別しない(Windows)。
func sepPrefix(dir string) string {
	return strings.ToLower(strings.TrimRight(dir, `\/`)) + string(filepath.Separator)
}

// KnownSubdirs は、dir 直下のサブフォルダ名(小文字)のうち、配下に動画が登録されているものを返す。
// フォルダを読み直したときに、「DB にまだ無い、新しいサブフォルダ」を見つけるために使う。
func (s *Store) KnownSubdirs(dir string) (map[string]struct{}, error) {
	prefix := sepPrefix(dir)
	rows, err := s.db.Query(`SELECT Path FROM Videos`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	known := map[string]struct{}{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		lp := strings.ToLower(p)
		if !strings.HasPrefix(lp, prefix) {
			continue
		}
		if name, _, ok := strings.Cut(lp[len(prefix):], string(filepath.Separator)); ok {
			known[name] = struct{}{}
		}
	}
	return known, rows.Err()
}

// ApplyDirScan は、フォルダ dir を(再帰せずに)読み直した結果を、1トランザクションで反映する。
//
//   - direct: dir 直下の動画。未登録は追加し、登録済みなのに、見つからなかったものは削除する。
//   - extra: DB にまだ無かった新しいサブフォルダを、再帰的に読んだ動画。追加する。
//   - presentSubdirs: いま dir 直下に存在するサブフォルダ名。DB にあるのに、ここに無いサブフォルダは
//     消えたので、その配下の動画をまとめて削除する。存在するサブフォルダの中身は、触らない
//     (そのフォルダを開いたときに読み直す)。
//
// 戻り値は (追加件数, 削除件数)。dir が読めなかったときは、これを呼ばないこと(何も削除しないため)。
func (s *Store) ApplyDirScan(dir string, direct, extra []ScannedFile, presentSubdirs []string) (added, removed int, err error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	added, err = upsertFiles(tx, append(append([]ScannedFile{}, direct...), extra...))
	if err != nil {
		return 0, 0, err
	}

	prefix := sepPrefix(dir)
	sep := string(filepath.Separator)
	directSet := make(map[string]struct{}, len(direct))
	for _, f := range direct {
		directSet[strings.ToLower(f.Path)] = struct{}{}
	}
	present := make(map[string]struct{}, len(presentSubdirs))
	for _, n := range presentSubdirs {
		present[strings.ToLower(n)] = struct{}{}
	}

	all, err := allPaths(tx)
	if err != nil {
		return 0, 0, err
	}
	var missing []string
	for _, p := range all {
		lp := strings.ToLower(p)
		if !strings.HasPrefix(lp, prefix) {
			continue
		}
		rel := lp[len(prefix):]
		if name, _, inSub := strings.Cut(rel, sep); inSub {
			if _, ok := present[name]; !ok { // サブフォルダごと消えた
				missing = append(missing, p)
			}
		} else if _, ok := directSet[lp]; !ok { // 直下のファイルが消えた
			missing = append(missing, p)
		}
	}
	if err = deleteVideos(tx, missing); err != nil {
		return 0, 0, err
	}
	removed = len(missing)

	err = tx.Commit()
	return added, removed, err
}

// SetWatched は視聴済みフラグを手動で切り替える。
func (s *Store) SetWatched(path string, watched bool) error {
	w := 0
	if watched {
		w = 1
	}
	_, err := s.db.Exec(`UPDATE Videos SET Watched = ? WHERE Path = ?`, w, path)
	return err
}

// UpdatePlaybackResult は再生位置と最終再生日時を保存する。
// watched が true のときだけ Watched を立てる(既に立っているものは、ここでは絶対に戻さない)。
func (s *Store) UpdatePlaybackResult(path string, positionMs int64, watched bool) error {
	w := 0
	if watched {
		w = 1
	}
	_, err := s.db.Exec(`
UPDATE Videos
SET LastPositionMs = ?,
    LastPlayedAt = ?,
    Watched = CASE WHEN ? = 1 THEN 1 ELSE Watched END
WHERE Path = ?`, positionMs, nowUTC(), w, path)
	return err
}

// ---- RootFolders ----

// RootFolders は登録済みのスキャン対象フォルダをパス順で返す。
func (s *Store) RootFolders() ([]string, error) {
	rows, err := s.db.Query(`SELECT Path FROM RootFolders ORDER BY Path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// AddRootFolder はスキャン対象フォルダを追加する(重複は無視)。
func (s *Store) AddRootFolder(path string) error {
	_, err := s.db.Exec(`INSERT OR IGNORE INTO RootFolders (Path) VALUES (?)`, path)
	return err
}

// RemoveRootFolder はスキャン対象フォルダを外す。
func (s *Store) RemoveRootFolder(path string) error {
	_, err := s.db.Exec(`DELETE FROM RootFolders WHERE Path = ?`, path)
	return err
}

// ---- Settings ----

// GetSetting は設定値を返す。未設定なら ("", false)。
func (s *Store) GetSetting(key string) (string, bool, error) {
	var v string
	err := s.db.QueryRow(`SELECT Value FROM Settings WHERE Key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return v, err == nil, err
}

// SetSetting は設定値を保存する。
func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`
INSERT INTO Settings (Key, Value) VALUES (?, ?)
ON CONFLICT(Key) DO UPDATE SET Value = excluded.Value`, key, value)
	return err
}

// ---- メタデータ(ffprobe の結果) ----

// UnprobedPaths は未取得のメタデータを持つ動画のパスを最大 limit 件返す。
func (s *Store) UnprobedPaths(limit int) ([]string, error) {
	rows, err := s.db.Query(`
SELECT v.Path FROM Videos v LEFT JOIN VideoMeta m ON m.Path = v.Path
WHERE COALESCE(m.Probed, 0) = 0 ORDER BY v.Path LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// CountUnprobed は未取得の件数を返す。
func (s *Store) CountUnprobed() (int, error) {
	var n int
	err := s.db.QueryRow(`
SELECT COUNT(1) FROM Videos v LEFT JOIN VideoMeta m ON m.Path = v.Path WHERE COALESCE(m.Probed, 0) = 0`).Scan(&n)
	return n, err
}

// SaveProbe は ffprobe の結果を保存する。取得に失敗した動画も probed=1 にして再試行を止める
// (壊れたファイルを毎回プローブしないため)。ファイルを更新すればスキャンで Probed が戻る。
func (s *Store) SaveProbe(path string, durationMs int64, width, height int, fps float64) error {
	_, err := s.db.Exec(`
INSERT INTO VideoMeta (Path, DurationMs, Width, Height, Fps, Probed) VALUES (?, ?, ?, ?, ?, 1)
ON CONFLICT(Path) DO UPDATE SET DurationMs = excluded.DurationMs, Width = excluded.Width,
    Height = excluded.Height, Fps = excluded.Fps, Probed = 1`, path, durationMs, width, height, fps)
	return err
}
