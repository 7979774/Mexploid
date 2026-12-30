// Package scan は登録フォルダを再帰的に走査して動画ファイルを列挙する。
package scan

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// 動画として扱う拡張子。
var videoExtensions = map[string]struct{}{
	".mp4": {}, ".mkv": {}, ".avi": {}, ".wmv": {}, ".mov": {}, ".flv": {}, ".webm": {},
	".ts": {}, ".m2ts": {}, ".mpg": {}, ".mpeg": {}, ".m4v": {}, ".3gp": {}, ".rm": {}, ".rmvb": {}, ".vob": {},
}

// IsVideo は拡張子から動画ファイルかどうかを返す。
func IsVideo(name string) bool {
	_, ok := videoExtensions[strings.ToLower(filepath.Ext(name))]
	return ok
}

// File はスキャンで見つかった動画ファイル。
type File struct {
	Path       string
	SizeBytes  int64
	ModifiedAt time.Time
}

// Options はスキャンの挙動。
type Options struct {
	// IncludeHidden が false のとき、隠し属性(Windows)/ドット始まり(その他)のファイル・フォルダを除く。
	IncludeHidden bool
	// RespectNoMedia が true のとき、.nomedia を含むフォルダ(とその配下)を除く。
	RespectNoMedia bool
}

// Result はスキャン結果。
type Result struct {
	Files []File
	// MissingRoots は存在しなかった(アクセスできなかった)ルートフォルダ。
	// NAS が未接続のときに「全動画が消えた」と誤解して DB から削除しないよう、呼び出し側が判断する。
	MissingRoots []string
	// SkippedDirs はアクセス拒否などで読めなかったフォルダ数。
	SkippedDirs int
}

// Scan は roots 以下を走査する。
//
// 逐次に走査する。フォルダ単位で並列にすると、小さなフォルダが大量にあるネットワーク共有では、
// かえって大幅に遅くなる。
func Scan(ctx context.Context, roots []string, opt Options, onProgress func(found int)) (Result, error) {
	var res Result
	for _, root := range roots {
		st, err := os.Stat(root)
		if err != nil || !st.IsDir() {
			res.MissingRoots = append(res.MissingRoots, root)
			continue
		}
		if err := scanRoot(ctx, root, opt, &res, onProgress); err != nil {
			return res, err
		}
	}
	return res, nil
}

// DirResult は1つのフォルダ(再帰しない)を読んだ結果。
type DirResult struct {
	// Files は、そのフォルダ直下の動画ファイル。
	Files []File
	// Subdirs は、直下のサブフォルダのフルパス(隠しフォルダは、設定に従って除く)。
	Subdirs []string
	// Excluded は、.nomedia があり、設定で反映するとき(このフォルダは、動画も配下も、対象外)。
	Excluded bool
}

// ScanDir は dir の直下だけを読む(サブフォルダの中は読まない)。フォルダを開いたときの、軽い読み直し用。
// dir を読めない(存在しない、未接続の NAS など)ときはエラーを返す。呼び出し側は、それを
// 「動画が全部消えた」とは解釈せずに、何も更新しないこと。
func ScanDir(dir string, opt Options) (DirResult, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return DirResult{}, err
	}
	if opt.RespectNoMedia && hasNoMedia(entries) {
		return DirResult{Excluded: true}, nil
	}
	var res DirResult
	for _, e := range entries {
		full := filepath.Join(dir, e.Name())
		if !opt.IncludeHidden && isHidden(full, e) {
			continue
		}
		if e.IsDir() {
			res.Subdirs = append(res.Subdirs, full)
			continue
		}
		if !IsVideo(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue // 読み取り途中で消えたファイルなど。次回の読み直しで拾う
		}
		res.Files = append(res.Files, File{Path: full, SizeBytes: info.Size(), ModifiedAt: info.ModTime()})
	}
	return res, nil
}

func scanRoot(ctx context.Context, root string, opt Options, res *Result, onProgress func(int)) error {
	stack := []string{root}
	for len(stack) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		dir := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		entries, err := os.ReadDir(dir)
		if err != nil {
			// アクセス拒否などは無視して続行する(件数だけ数える)。
			res.SkippedDirs++
			continue
		}
		if opt.RespectNoMedia && hasNoMedia(entries) {
			continue
		}
		for _, e := range entries {
			full := filepath.Join(dir, e.Name())
			if !opt.IncludeHidden && isHidden(full, e) {
				continue
			}
			if e.IsDir() {
				stack = append(stack, full)
				continue
			}
			if !IsVideo(e.Name()) {
				continue
			}
			info, err := e.Info()
			if err != nil {
				res.SkippedDirs++
				continue
			}
			res.Files = append(res.Files, File{Path: full, SizeBytes: info.Size(), ModifiedAt: info.ModTime()})
			if onProgress != nil && len(res.Files)%200 == 0 {
				onProgress(len(res.Files))
			}
		}
	}
	return nil
}

func hasNoMedia(entries []fs.DirEntry) bool {
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(e.Name(), ".nomedia") {
			return true
		}
	}
	return false
}
