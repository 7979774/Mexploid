package db

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func openTemp(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func file(p string, size int64) ScannedFile {
	return ScannedFile{Path: p, SizeBytes: size, ModifiedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
}

func TestApplyScan_AddKeepsWatchedAndRemovesMissing(t *testing.T) {
	s := openTemp(t)

	added, removed, err := s.ApplyScan([]ScannedFile{file(`D:\v\a.mp4`, 10), file(`D:\v\b.mp4`, 20)})
	if err != nil || added != 2 || removed != 0 {
		t.Fatalf("初回: added=%d removed=%d err=%v", added, removed, err)
	}
	if err := s.SetWatched(`D:\v\a.mp4`, true); err != nil {
		t.Fatal(err)
	}

	// 2回目: a は残り、b は消え、c が増える。視聴済みは保持される。
	added, removed, err = s.ApplyScan([]ScannedFile{file(`D:\v\a.mp4`, 10), file(`D:\v\c.mp4`, 30)})
	if err != nil || added != 1 || removed != 1 {
		t.Fatalf("2回目: added=%d removed=%d err=%v", added, removed, err)
	}
	list, err := s.ListVideos()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Path != `D:\v\a.mp4` || !list[0].Watched || list[1].Path != `D:\v\c.mp4` {
		t.Fatalf("一覧が想定と違う: %+v", list)
	}
	if list[0].SizeBytes != 10 || list[1].SizeBytes != 30 {
		t.Fatalf("サイズが保存されていない: %+v", list)
	}
}

func TestApplyScan_ChangedFileResetsProbed(t *testing.T) {
	s := openTemp(t)
	p := `D:\v\a.mp4`
	if _, _, err := s.ApplyScan([]ScannedFile{file(p, 10)}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveProbe(p, 90_000, 1920, 1080, 23.976); err != nil {
		t.Fatal(err)
	}
	v, _ := s.GetVideo(p)
	if !v.Probed || v.DurationMs != 90_000 || v.Width != 1920 {
		t.Fatalf("プローブ結果が保存されていない: %+v", v)
	}

	// 同じサイズ・更新日時なら Probed は保持される。
	if _, _, err := s.ApplyScan([]ScannedFile{file(p, 10)}); err != nil {
		t.Fatal(err)
	}
	if v, _ = s.GetVideo(p); !v.Probed {
		t.Fatal("変更が無いのに Probed が戻った")
	}
	// サイズが変わったら Probed が 0 に戻る(再プローブ対象)。
	if _, _, err := s.ApplyScan([]ScannedFile{file(p, 11)}); err != nil {
		t.Fatal(err)
	}
	if v, _ = s.GetVideo(p); v.Probed {
		t.Fatal("ファイルが変わったのに Probed が残っている")
	}
	n, _ := s.CountUnprobed()
	if n != 1 {
		t.Fatalf("CountUnprobed = %d, want 1", n)
	}
}

func paths(t *testing.T, s *Store) []string {
	t.Helper()
	list, err := s.ListVideos()
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(list))
	for i, v := range list {
		out[i] = v.Path
	}
	return out
}

func seed(t *testing.T, s *Store, ps ...string) {
	t.Helper()
	fs := make([]ScannedFile, len(ps))
	for i, p := range ps {
		fs[i] = file(p, 1)
	}
	if _, _, err := s.ApplyScan(fs); err != nil {
		t.Fatal(err)
	}
}

func TestKnownSubdirs(t *testing.T) {
	s := openTemp(t)
	seed(t, s, `D:\v\a.mp4`, `D:\v\Sub1\b.mp4`, `D:\v\Sub1\deep\c.mp4`, `D:\v\Sub2\d.mp4`, `D:\other\e.mp4`, `D:\vv\f.mp4`)

	got, err := s.KnownSubdirs(`d:\V\`) // 大文字小文字・末尾の区切りは問わない
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("KnownSubdirs = %v", got)
	}
	for _, want := range []string{"sub1", "sub2"} {
		if _, ok := got[want]; !ok {
			t.Errorf("%s が無い: %v", want, got)
		}
	}
	// 直下のファイル(a.mp4)や、名前が前方一致するだけの別フォルダ(D:\vv)は含まない。
	if _, ok := got["a.mp4"]; ok {
		t.Error("直下のファイルをフォルダとして数えている")
	}
}

func TestApplyDirScan_AddRemoveAndKeepOthers(t *testing.T) {
	s := openTemp(t)
	seed(t, s,
		`D:\v\keep.mp4`, `D:\v\gone.mp4`,
		`D:\v\Sub1\b.mp4`, `D:\v\Sub1\deep\c.mp4`, // 存在するサブフォルダ: 触らない
		`D:\v\Vanished\x.mp4`, `D:\v\Vanished\y\z.mp4`, // サブフォルダごと消えた
		`D:\other\e.mp4`, `D:\vv\f.mp4`) // 別のフォルダ: 触らない
	if err := s.SetWatched(`D:\v\keep.mp4`, true); err != nil {
		t.Fatal(err)
	}

	added, removed, err := s.ApplyDirScan(`D:\v`,
		[]ScannedFile{file(`D:\v\keep.mp4`, 1), file(`D:\v\new.mp4`, 2)}, // 直下: keep は残り、new が増え、gone が消えた
		[]ScannedFile{file(`D:\v\Fresh\n.mp4`, 3)},                       // 新しいサブフォルダの中身
		[]string{"Sub1", "Fresh"})                                        // Vanished は、もう無い
	if err != nil {
		t.Fatal(err)
	}
	if added != 2 || removed != 3 { // 追加: new, n / 削除: gone, Vanished\x, Vanished\y\z
		t.Fatalf("added=%d removed=%d", added, removed)
	}
	want := map[string]bool{
		`D:\v\keep.mp4`: true, `D:\v\new.mp4`: true, `D:\v\Fresh\n.mp4`: true,
		`D:\v\Sub1\b.mp4`: true, `D:\v\Sub1\deep\c.mp4`: true,
		`D:\other\e.mp4`: true, `D:\vv\f.mp4`: true,
	}
	got := paths(t, s)
	if len(got) != len(want) {
		t.Fatalf("残った動画 = %v", got)
	}
	for _, p := range got {
		if !want[p] {
			t.Errorf("想定外の動画が残っている: %s", p)
		}
	}
	// 既存の視聴状態は保持される。
	if v, _ := s.GetVideo(`D:\v\keep.mp4`); v == nil || !v.Watched {
		t.Fatalf("視聴済みが保持されていない: %+v", v)
	}
	// 孤立した VideoMeta が残らない(消した動画の分)。
	n, _ := s.CountUnprobed()
	if n != len(want) {
		t.Fatalf("CountUnprobed = %d, want %d", n, len(want))
	}
}

func TestApplyDirScan_EmptyResultRemovesOnlyThatFolder(t *testing.T) {
	// .nomedia が付いた(=対象外になった)フォルダは、直下も配下も空で反映される。
	s := openTemp(t)
	seed(t, s, `D:\v\a.mp4`, `D:\v\Sub\b.mp4`, `D:\w\c.mp4`)
	added, removed, err := s.ApplyDirScan(`D:\v`, nil, nil, nil)
	if err != nil || added != 0 || removed != 2 {
		t.Fatalf("added=%d removed=%d err=%v", added, removed, err)
	}
	if got := paths(t, s); len(got) != 1 || got[0] != `D:\w\c.mp4` {
		t.Fatalf("残った動画 = %v", got)
	}
}

func TestApplyDirScan_ChangedFileIsReprobed(t *testing.T) {
	s := openTemp(t)
	seed(t, s, `D:\v\a.mp4`)
	_ = s.SaveProbe(`D:\v\a.mp4`, 1000, 1280, 720, 24)
	// 同じサイズ・更新日時なら、取得済みのまま。
	if _, _, err := s.ApplyDirScan(`D:\v`, []ScannedFile{file(`D:\v\a.mp4`, 1)}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.GetVideo(`D:\v\a.mp4`); !v.Probed {
		t.Fatal("変更が無いのに Probed が戻った")
	}
	// 中身が変わった(サイズが違う)ら、再取得の対象に戻る。
	if _, _, err := s.ApplyDirScan(`D:\v`, []ScannedFile{file(`D:\v\a.mp4`, 99)}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.GetVideo(`D:\v\a.mp4`); v.Probed {
		t.Fatal("ファイルが変わったのに Probed が残っている")
	}
}

func TestUpdatePlaybackResult_NeverUnsetsWatched(t *testing.T) {
	s := openTemp(t)
	p := `D:\v\a.mp4`
	_, _, _ = s.ApplyScan([]ScannedFile{file(p, 1)})

	if err := s.UpdatePlaybackResult(p, 12_000, false); err != nil {
		t.Fatal(err)
	}
	v, _ := s.GetVideo(p)
	if v.Watched || v.LastPositionMs != 12_000 || v.LastPlayedAt == "" {
		t.Fatalf("途中保存が想定と違う: %+v", v)
	}
	if err := s.UpdatePlaybackResult(p, 0, true); err != nil {
		t.Fatal(err)
	}
	// watched=false で更新しても、立った Watched は戻らない。
	if err := s.UpdatePlaybackResult(p, 5_000, false); err != nil {
		t.Fatal(err)
	}
	if v, _ = s.GetVideo(p); !v.Watched {
		t.Fatal("Watched が false に戻った")
	}
	// 手動の切り替えでは戻せる。
	if err := s.SetWatched(p, false); err != nil {
		t.Fatal(err)
	}
	if v, _ = s.GetVideo(p); v.Watched {
		t.Fatal("SetWatched(false) が効いていない")
	}
}

func TestRootFoldersAndSettings(t *testing.T) {
	s := openTemp(t)
	_ = s.AddRootFolder(`D:\b`)
	_ = s.AddRootFolder(`D:\a`)
	_ = s.AddRootFolder(`D:\a`) // 重複は無視
	roots, _ := s.RootFolders()
	if len(roots) != 2 || roots[0] != `D:\a` {
		t.Fatalf("roots = %v", roots)
	}
	_ = s.RemoveRootFolder(`D:\a`)
	if roots, _ = s.RootFolders(); len(roots) != 1 {
		t.Fatalf("roots after remove = %v", roots)
	}

	if _, ok, _ := s.GetSetting("k"); ok {
		t.Fatal("未設定なのに ok")
	}
	_ = s.SetSetting("k", "v1")
	_ = s.SetSetting("k", "v2")
	if v, ok, _ := s.GetSetting("k"); !ok || v != "v2" {
		t.Fatalf("GetSetting = %q %v", v, ok)
	}
}

// 旧形式の既存 DB(VideoMeta なし・LastPlayedAt が o 形式)をそのまま開けること。
func TestOpen_ExistingLegacyDatabase(t *testing.T) {
	dir := t.TempDir()
	raw, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "library.db")))
	if err != nil {
		t.Fatal(err)
	}
	_, err = raw.Exec(`
CREATE TABLE Videos (Path TEXT PRIMARY KEY, Watched INTEGER NOT NULL DEFAULT 0, LastPositionMs INTEGER NOT NULL DEFAULT 0, LastPlayedAt TEXT NULL, AddedAt TEXT NOT NULL);
CREATE TABLE RootFolders (Path TEXT PRIMARY KEY);
CREATE TABLE Settings (Key TEXT PRIMARY KEY, Value TEXT NOT NULL);
INSERT INTO Videos VALUES ('D:\x\1.mkv', 1, 0, '2026-09-12T08:12:34.1234567Z', '2026-09-01T00:00:00.0000000Z');
INSERT INTO Settings VALUES ('PlayerExePath', 'D:\mpc\mpc-be64.exe');`)
	if err != nil {
		t.Fatal(err)
	}
	_ = raw.Close()

	s, err := Open(dir)
	if err != nil {
		t.Fatalf("既存 DB を開けない: %v", err)
	}
	defer s.Close()
	list, err := s.ListVideos()
	if err != nil || len(list) != 1 || !list[0].Watched || list[0].LastPlayedAt != "2026-09-12T08:12:34.1234567Z" {
		t.Fatalf("既存行の読み取りが想定と違う: %+v err=%v", list, err)
	}
	if v, ok, _ := s.GetSetting("PlayerExePath"); !ok || v != `D:\mpc\mpc-be64.exe` {
		t.Fatalf("既存設定: %q %v", v, ok)
	}
}

// 別の接続が書き込み中(メタデータ取得の保存など)でも、フォルダの読み直しは、待ってから成功するはず。
// 「読んでから書く」形のトランザクションは、書き込みの権利を後から取りに行くと、待たずにすぐ
// database is locked (SQLITE_BUSY) になる。最初から書き込みの権利を取って始めれば、待てる。
func TestApplyDirScan_WaitsForConcurrentWriter(t *testing.T) {
	s := openTemp(t)
	if _, _, err := s.ApplyScan([]ScannedFile{file(`D:\v\a.mp4`, 1)}); err != nil {
		t.Fatal(err)
	}

	// 別の接続が、未コミットの書き込みを持っている状態を作る。
	other, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Exec(`UPDATE Videos SET Watched = 1 WHERE Path = ?`, `D:\v\a.mp4`); err != nil {
		t.Fatal(err)
	}
	const hold = 300 * time.Millisecond
	go func() {
		time.Sleep(hold)
		_ = other.Commit()
	}()

	// 直下に動画が無い(= 先に何も書かず、読んでから削除に進む)読み直し。
	start := time.Now()
	_, removed, err := s.ApplyDirScan(`D:\v`, nil, nil, nil)
	if err != nil {
		t.Fatalf("書き込み中の接続があると失敗した(待てていない): %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	if time.Since(start) < hold/2 {
		t.Fatalf("相手の書き込みが終わるのを待っていない: %v", time.Since(start))
	}
}

// 変更の無いファイルは、毎回書き直さない(スキャンのたびに全件を書くと、動画の数だけ DB が重くなる)。
// VideoMeta / Videos への書き込みをトリガーで数えて確かめる。
func TestApplyScan_UnchangedFilesAreNotRewritten(t *testing.T) {
	s := openTemp(t)
	if _, err := s.db.Exec(`
CREATE TABLE WriteLog (What TEXT);
CREATE TRIGGER MetaIns AFTER INSERT ON VideoMeta BEGIN INSERT INTO WriteLog VALUES ('meta-insert'); END;
CREATE TRIGGER MetaUpd AFTER UPDATE ON VideoMeta BEGIN INSERT INTO WriteLog VALUES ('meta-update'); END;
CREATE TRIGGER VideoIns AFTER INSERT ON Videos BEGIN INSERT INTO WriteLog VALUES ('video-insert'); END;
CREATE TRIGGER VideoUpd AFTER UPDATE ON Videos BEGIN INSERT INTO WriteLog VALUES ('video-update'); END;`); err != nil {
		t.Fatal(err)
	}
	writes := func() []string {
		t.Helper()
		rows, err := s.db.Query(`SELECT What FROM WriteLog ORDER BY rowid`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var w string
			if err := rows.Scan(&w); err != nil {
				t.Fatal(err)
			}
			out = append(out, w)
		}
		return out
	}
	clearLog := func() {
		t.Helper()
		if _, err := s.db.Exec(`DELETE FROM WriteLog`); err != nil {
			t.Fatal(err)
		}
	}
	apply := func(fs ...ScannedFile) (added int) {
		t.Helper()
		a, _, err := s.ApplyScan(fs)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}

	a, b, c := `D:\v\a.mp4`, `D:\v\b.mp4`, `D:\v\c.mp4`
	base := []ScannedFile{file(a, 1), file(b, 2), file(c, 3)}
	if n := apply(base...); n != 3 {
		t.Fatalf("初回の追加 = %d", n)
	}
	if got := writes(); len(got) != 6 {
		t.Fatalf("初回は 3 件を追加するはず: %v", got)
	}

	// 1. 何も変わっていない再スキャン: 書き込みは 0 件。追加も 0 件。
	clearLog()
	if n := apply(base...); n != 0 {
		t.Fatalf("追加 = %d, want 0", n)
	}
	if got := writes(); len(got) != 0 {
		t.Fatalf("変更が無いのに書き込みがある: %v", got)
	}

	// 2. サイズが変わったファイルだけ書く。Probed は戻る。
	if err := s.SaveProbe(b, 1000, 1280, 720, 30); err != nil {
		t.Fatal(err)
	}
	clearLog()
	changed := []ScannedFile{file(a, 1), file(b, 22), file(c, 3)}
	apply(changed...)
	if got := writes(); len(got) != 1 || got[0] != "meta-update" {
		t.Fatalf("サイズ変更の 1 件だけ書くはず: %v", got)
	}
	if v, _ := s.GetVideo(b); v.Probed || v.SizeBytes != 22 {
		t.Fatalf("サイズ変更後: %+v", v)
	}

	// 3. 更新日時だけ変わった場合も書く。
	if err := s.SaveProbe(a, 1000, 1280, 720, 30); err != nil {
		t.Fatal(err)
	}
	clearLog()
	touched := ScannedFile{Path: a, SizeBytes: 1, ModifiedAt: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}
	apply(touched, changed[1], changed[2])
	if got := writes(); len(got) != 1 || got[0] != "meta-update" {
		t.Fatalf("更新日時の変更の 1 件だけ書くはず: %v", got)
	}
	if v, _ := s.GetVideo(a); v.Probed || v.ModifiedAt != "2027-01-01T00:00:00Z" {
		t.Fatalf("更新日時の変更後: %+v", v)
	}

	// 4. 更新日時が NULL の行(外部要因など)は、書き直して補う。
	if _, err := s.db.Exec(`UPDATE VideoMeta SET ModifiedAt = NULL WHERE Path = ?`, c); err != nil {
		t.Fatal(err)
	}
	clearLog()
	apply(touched, changed[1], changed[2])
	if got := writes(); len(got) != 1 || got[0] != "meta-update" {
		t.Fatalf("NULL の補完: %v", got)
	}
	if v, _ := s.GetVideo(c); v.ModifiedAt == "" {
		t.Fatalf("更新日時が補われていない: %+v", v)
	}

	// 5. VideoMeta の行だけが無い動画は、追加扱いにはせず(視聴状態を保つ)、メタ情報を作り直す。
	if err := s.SetWatched(b, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DELETE FROM VideoMeta WHERE Path = ?`, b); err != nil {
		t.Fatal(err)
	}
	clearLog()
	if n := apply(touched, changed[1], changed[2]); n != 0 {
		t.Fatalf("Videos には有る動画を追加扱いにした: %d", n)
	}
	if got := writes(); len(got) != 1 || got[0] != "meta-insert" {
		t.Fatalf("メタ情報の作り直し: %v", got)
	}
	if v, _ := s.GetVideo(b); !v.Watched || v.SizeBytes != 22 {
		t.Fatalf("作り直し後: %+v", v)
	}
}
