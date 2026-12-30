package main

// ウィンドウのシステムメニュー(タイトルバーの右クリックで出る、標準のメニュー)のコマンド番号。
// Win32 の SC_* と同じ値。
const (
	scSize     uintptr = 0xF000
	scMove     uintptr = 0xF010
	scMinimize uintptr = 0xF020
	scMaximize uintptr = 0xF030
	scClose    uintptr = 0xF060
	scRestore  uintptr = 0xF120
)

// systemMenuEnabled は、ウィンドウが最大化されているかどうかで、メニューの各項目が選べるかを返す。
// 標準のタイトルバーと同じ挙動にする: 最大化中は「元に戻す」だけが選べて、「移動」「サイズ変更」「最大化」は
// 選べない。通常のときはその逆。「最小化」と「閉じる」は、いつでも選べる。
//
// フレームレスのウィンドウでは、OS が項目の有効/無効を更新してくれない(タイトルバーとして扱われない)ので、
// メニューを出す前に、ここで決めた状態を設定する。
func systemMenuEnabled(maximised bool) map[uintptr]bool {
	return map[uintptr]bool{
		scRestore:  maximised,
		scMove:     !maximised,
		scSize:     !maximised,
		scMinimize: true,
		scMaximize: !maximised,
		scClose:    true,
	}
}
