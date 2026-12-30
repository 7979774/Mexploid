package scan

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func touch(t *testing.T, p string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

func names(res Result, root string) []string {
	out := []string{}
	for _, f := range res.Files {
		rel, _ := filepath.Rel(root, f.Path)
		out = append(out, filepath.ToSlash(rel))
	}
	sort.Strings(out)
	return out
}

func TestIsVideo(t *testing.T) {
	for _, n := range []string{"a.mp4", "A.MKV", "x.m2ts", "y.RmVb"} {
		if !IsVideo(n) {
			t.Errorf("%s は動画のはず", n)
		}
	}
	for _, n := range []string{"a.txt", "b.jpg", "noext", "c.mp4.bak"} {
		if IsVideo(n) {
			t.Errorf("%s は動画ではないはず", n)
		}
	}
}

func TestScan_RecursiveAndSizes(t *testing.T) {
	root := t.TempDir()
	touch(t, filepath.Join(root, "a.mp4"), 5)
	touch(t, filepath.Join(root, "sub", "b.MKV"), 7)
	touch(t, filepath.Join(root, "sub", "deep", "c.avi"), 9)
	touch(t, filepath.Join(root, "sub", "note.txt"), 1)

	res, err := Scan(context.Background(), []string{root}, Options{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := names(res, root)
	want := []string{"a.mp4", "sub/b.MKV", "sub/deep/c.avi"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	for _, f := range res.Files {
		if f.SizeBytes == 0 || f.ModifiedAt.IsZero() {
			t.Errorf("サイズ・更新日時が入っていない: %+v", f)
		}
	}
}

func TestScan_NoMediaSkipsFolderAndDescendants(t *testing.T) {
	root := t.TempDir()
	touch(t, filepath.Join(root, "keep", "a.mp4"), 1)
	touch(t, filepath.Join(root, "skip", ".nomedia"), 0)
	touch(t, filepath.Join(root, "skip", "b.mp4"), 1)
	touch(t, filepath.Join(root, "skip", "inner", "c.mp4"), 1)

	res, _ := Scan(context.Background(), []string{root}, Options{RespectNoMedia: true}, nil)
	if got := names(res, root); len(got) != 1 || got[0] != "keep/a.mp4" {
		t.Fatalf("RespectNoMedia=true: %v", got)
	}
	res, _ = Scan(context.Background(), []string{root}, Options{RespectNoMedia: false}, nil)
	if got := names(res, root); len(got) != 3 {
		t.Fatalf("RespectNoMedia=false: %v", got)
	}
}

func TestScan_MissingRootIsReportedNotSilentlyEmpty(t *testing.T) {
	root := t.TempDir()
	touch(t, filepath.Join(root, "a.mp4"), 1)
	missing := filepath.Join(root, "no-such-dir")

	res, err := Scan(context.Background(), []string{root, missing}, Options{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.MissingRoots) != 1 || res.MissingRoots[0] != missing {
		t.Fatalf("MissingRoots = %v", res.MissingRoots)
	}
	if len(res.Files) != 1 {
		t.Fatalf("存在するルートの結果は返るはず: %v", names(res, root))
	}
}

func TestScanDir_DirectFilesAndSubdirsOnly(t *testing.T) {
	root := t.TempDir()
	touch(t, filepath.Join(root, "a.mp4"), 5)
	touch(t, filepath.Join(root, "メモ.txt"), 1)
	touch(t, filepath.Join(root, "sub", "b.mkv"), 7)
	touch(t, filepath.Join(root, "empty", "keep"), 0)

	res, err := ScanDir(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Excluded {
		t.Fatal("Excluded=false のはず")
	}
	if len(res.Files) != 1 || filepath.Base(res.Files[0].Path) != "a.mp4" || res.Files[0].SizeBytes != 5 || res.Files[0].ModifiedAt.IsZero() {
		t.Fatalf("Files = %+v", res.Files)
	}
	// サブフォルダの中(b.mkv)は読まない。サブフォルダの一覧だけ返す。
	var subs []string
	for _, s := range res.Subdirs {
		subs = append(subs, filepath.Base(s))
	}
	sort.Strings(subs)
	if len(subs) != 2 || subs[0] != "empty" || subs[1] != "sub" {
		t.Fatalf("Subdirs = %v", subs)
	}
}

func TestScanDir_NoMediaAndMissing(t *testing.T) {
	root := t.TempDir()
	touch(t, filepath.Join(root, ".nomedia"), 0)
	touch(t, filepath.Join(root, "a.mp4"), 1)
	touch(t, filepath.Join(root, "sub", "b.mp4"), 1)

	res, err := ScanDir(root, Options{RespectNoMedia: true})
	if err != nil || !res.Excluded || len(res.Files) != 0 || len(res.Subdirs) != 0 {
		t.Fatalf("RespectNoMedia=true: %+v err=%v", res, err)
	}
	res, err = ScanDir(root, Options{RespectNoMedia: false})
	if err != nil || res.Excluded || len(res.Files) != 1 || len(res.Subdirs) != 1 {
		t.Fatalf("RespectNoMedia=false: %+v err=%v", res, err)
	}
	// 読めないフォルダ(未接続の NAS など)は、空の結果ではなく、エラーで返す。
	if _, err := ScanDir(filepath.Join(root, "no-such-dir"), Options{}); err == nil {
		t.Fatal("存在しないフォルダはエラーのはず")
	}
}

func TestScan_Cancel(t *testing.T) {
	root := t.TempDir()
	touch(t, filepath.Join(root, "a.mp4"), 1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Scan(ctx, []string{root}, Options{}, nil); err == nil {
		t.Fatal("キャンセル済みの context ではエラーを返すはず")
	}
}
