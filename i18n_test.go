package main

import "testing"

func TestResolveLanguage(t *testing.T) {
	cases := []struct{ setting, osLang, want string }{
		{langJa, "en-US", langJa},
		{langEn, "ja-JP", langEn},
		{langAuto, "ja-JP", langJa},
		{langAuto, "JA", langJa},
		{langAuto, "en-US", langEn},
		{langAuto, "de-DE", langEn}, // 日本語以外は英語
		{langAuto, "", langEn},
		{"xx", "ja-JP", langJa}, // 不正な設定値は auto と同じ
	}
	for _, c := range cases {
		if got := resolveLanguage(c.setting, c.osLang); got != c.want {
			t.Errorf("resolveLanguage(%q, %q) = %q, want %q", c.setting, c.osLang, got, c.want)
		}
	}
}

func TestBackend_Language(t *testing.T) {
	a, _ := newTestApp(t)

	if s, _ := a.Settings(); s.Language != langAuto {
		t.Fatalf("既定の言語の設定 = %q", s.Language)
	}
	if err := a.SetLanguage(langEn); err != nil {
		t.Fatalf("SetLanguage: %v", err)
	}
	if s, _ := a.Settings(); s.Language != langEn {
		t.Fatalf("保存した言語の設定 = %q", s.Language)
	}
	if got := a.tr("日本語", "English"); got != "English" {
		t.Fatalf("英語にしたあとの文言 = %q", got)
	}
	if err := a.SetLanguage(langJa); err != nil {
		t.Fatalf("SetLanguage: %v", err)
	}
	if got := a.tr("日本語", "English"); got != "日本語" {
		t.Fatalf("日本語にしたあとの文言 = %q", got)
	}
	// 不正な値は保存しない。
	if err := a.SetLanguage("fr"); err == nil {
		t.Fatal("SetLanguage(fr) はエラーになるはず")
	}
	if s, _ := a.Settings(); s.Language != langJa {
		t.Fatalf("不正な値を指定した後の設定 = %q", s.Language)
	}
	// DB に不正な値が入っていても、auto として扱う。
	_ = a.store.SetSetting(keyLanguage, "zz")
	if v := a.languageSetting(); v != langAuto {
		t.Fatalf("不正な保存値のときの設定 = %q", v)
	}
}
