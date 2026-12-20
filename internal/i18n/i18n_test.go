package i18n

import (
	"reflect"
	"strings"
	"testing"
)

func TestSupportedLocalesAndParsing(t *testing.T) {
	supported := SupportedLocales()
	if len(supported) != 3 {
		t.Fatalf("len(SupportedLocales()) = %d, want 3", len(supported))
	}
	if supported[0] != LocaleZhCN || supported[1] != LocaleEn || supported[2] != LocaleEo {
		t.Fatalf("unexpected SupportedLocales order: %v", supported)
	}

	if LocaleDisplayName(LocaleZhCN) != "简体中文" ||
		LocaleDisplayName(LocaleEn) != "English" ||
		LocaleDisplayName(LocaleEo) != "Esperanto" {
		t.Fatalf("unexpected display names: %q %q %q",
			LocaleDisplayName(LocaleZhCN), LocaleDisplayName(LocaleEn), LocaleDisplayName(LocaleEo))
	}

	cases := []struct {
		raw  string
		want Locale
	}{
		{"", LocaleZhCN},
		{"zh", LocaleZhCN},
		{"zh-CN", LocaleZhCN},
		{"zh_CN", LocaleZhCN},
		{"zh-Hans", LocaleZhCN},
		{"简体中文", LocaleZhCN},
		{"en", LocaleEn},
		{"en-US", LocaleEn},
		{"en_GB", LocaleEn},
		{"English", LocaleEn},
		{"eo", LocaleEo},
		{"eo-001", LocaleEo},
		{"Esperanto", LocaleEo},
		{"世界语", LocaleEo},
		{"unknown-xx", DefaultLocale},
	}
	for _, tc := range cases {
		if got := ParseLocale(tc.raw); got != tc.want {
			t.Errorf("ParseLocale(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestAllCatalogFieldsPopulatedAndDistinct(t *testing.T) {
	expectedPresetIDs := []string{
		"vermilion", "yellow", "deep-blue", "white", "black",
		"emerald", "orange", "purple", "cyan", "magenta",
		"lime", "crimson", "indigo", "amber", "slate",
	}

	for _, loc := range SupportedLocales() {
		cat := For(loc)
		if cat.Locale != loc {
			t.Fatalf("For(%q).Locale = %q", loc, cat.Locale)
		}

		// Verify every string field in Strings is non-empty.
		v := reflect.ValueOf(cat)
		typ := v.Type()
		for i := 0; i < v.NumField(); i++ {
			f := v.Field(i)
			if f.Kind() == reflect.String && strings.TrimSpace(f.String()) == "" {
				t.Errorf("locale %q has empty string field %s", loc, typ.Field(i).Name)
			}
		}

		// Verify all 15 color presets have translations.
		for _, id := range expectedPresetIDs {
			name := cat.ColorPresetName(id, "")
			if name == "" || name == cat.ColorPresetUnknownLbl {
				t.Errorf("locale %q missing color preset name for %q", loc, id)
			}
		}

		// Verify format helpers produce valid strings without fmt errors.
		formatted := []string{
			cat.ZoomBoxTitle(2.5),
			cat.ZoomBoxScaleBadge(2.5),
			cat.ZoomBoxDwellBadge(1.5),
			cat.ZoomBoxDwellHint(1.5),
			cat.ZoomBoxStatusIdle(100, 200, 1.5),
			cat.ZoomBoxStatusPending(1, 100, 200, 1.5),
			cat.ZoomBoxStatusPending(3, 100, 200, 1.5),
			cat.ZoomBoxTooltip(2.5),
			cat.ThemeTooltip(cat.ThemeLightLabel),
			cat.FormatStatusInking(cat.ModePenLabel),
			cat.FormatStatusHold(cat.ModePenLabel, cat.KeySpaceLabel),
			cat.FormatStatusDraw(cat.ModePenLabel),
			cat.FormatSpringSummary(50, 260, 24.0),
		}
		for _, s := range formatted {
			if strings.Contains(s, "%!") || strings.TrimSpace(s) == "" {
				t.Errorf("locale %q malformed formatted string: %q", loc, s)
			}
		}
	}

	// Ensure Esperanto catalog contains authentic Esperanto diacritics.
	eo := For(LocaleEo)
	if !strings.Contains(eo.DrawingModesGroup, "ĝ") ||
		!strings.Contains(eo.DragToolbarTooltip, "ĉ") ||
		!strings.Contains(eo.ZoomBoxTooltip(2.5), "Ŝ") ||
		!strings.Contains(eo.SmoothingLabel, "ŭ") {
		t.Fatalf("Esperanto catalog missing expected diacritics: %+v", eo)
	}

	// Ensure the 3 catalogs actually differ in key labels.
	zh := For(LocaleZhCN)
	en := For(LocaleEn)
	if zh.SettingsLabel == en.SettingsLabel || en.SettingsLabel == eo.SettingsLabel || zh.SettingsLabel == eo.SettingsLabel {
		t.Fatalf("SettingsLabel not distinct across locales: zh=%q en=%q eo=%q", zh.SettingsLabel, en.SettingsLabel, eo.SettingsLabel)
	}
	if zh.ZoomBoxCommitLabel == en.ZoomBoxCommitLabel || en.ZoomBoxCommitLabel == eo.ZoomBoxCommitLabel {
		t.Fatalf("ZoomBoxCommitLabel not distinct across locales")
	}
	if zh.SniperSlowdownLabel == en.SniperSlowdownLabel || en.SniperSlowdownLabel == eo.SniperSlowdownLabel ||
		zh.BeautifyEnabledLabel == en.BeautifyEnabledLabel || en.BeautifyEnabledLabel == eo.BeautifyEnabledLabel ||
		zh.PredictionEnabledLabel == en.PredictionEnabledLabel || en.PredictionEnabledLabel == eo.PredictionEnabledLabel ||
		zh.LigatureModeLabel == en.LigatureModeLabel || en.LigatureModeLabel == eo.LigatureModeLabel ||
		zh.LigatureModeTooltip == en.LigatureModeTooltip || en.LigatureModeTooltip == eo.LigatureModeTooltip {
		t.Fatalf("handwriting-feel labels not distinct across locales")
	}
	if !strings.Contains(eo.LigatureModeTooltip, "ĉ") {
		t.Fatalf("Esperanto LigatureModeTooltip missing expected diacritic: %q", eo.LigatureModeTooltip)
	}
	if zh.ModeHandwriteTextLabel == en.ModeHandwriteTextLabel || en.ModeHandwriteTextLabel == eo.ModeHandwriteTextLabel ||
		zh.StatusHandwriteText == en.StatusHandwriteText || en.StatusHandwriteText == eo.StatusHandwriteText ||
		zh.HandwriteInputPlaceholder == en.HandwriteInputPlaceholder || en.HandwriteInputPlaceholder == eo.HandwriteInputPlaceholder ||
		zh.HandwriteFontSizeLabel == en.HandwriteFontSizeLabel || en.HandwriteFontSizeLabel == eo.HandwriteFontSizeLabel ||
		zh.TouchpadEnabledLabel == en.TouchpadEnabledLabel || en.TouchpadEnabledLabel == eo.TouchpadEnabledLabel ||
		zh.TouchpadTargetLabel == en.TouchpadTargetLabel || en.TouchpadTargetLabel == eo.TouchpadTargetLabel ||
		zh.TouchpadSuppressLabel == en.TouchpadSuppressLabel || en.TouchpadSuppressLabel == eo.TouchpadSuppressLabel {
		t.Fatalf("handwrite-text and touchpad labels not distinct across locales")
	}
	if !strings.Contains(eo.TouchpadEnabledLabel, "ŝ") ||
		!strings.Contains(eo.TouchpadSuppressLabel, "ŝ") ||
		!strings.Contains(eo.HandwriteFontSizeSliderLabel, "Ŝ") {
		t.Fatalf("Esperanto new feature strings missing expected diacritics: %q %q %q",
			eo.TouchpadEnabledLabel, eo.TouchpadSuppressLabel, eo.HandwriteFontSizeSliderLabel)
	}
	if zh.WhiteboardModeLabel != "白板背景" || en.WhiteboardModeLabel != "Whiteboard" || eo.WhiteboardModeLabel != "Blanktabulo" {
		t.Fatalf("unexpected WhiteboardModeLabel across locales: zh=%q en=%q eo=%q",
			zh.WhiteboardModeLabel, en.WhiteboardModeLabel, eo.WhiteboardModeLabel)
	}
	if zh.WhiteboardToggleTooltip != "切换白板 / 透明背景 (B)" ||
		en.WhiteboardToggleTooltip != "Toggle Whiteboard / Transparent (B)" ||
		eo.WhiteboardToggleTooltip != "Ŝalti blanktabulon / travideblon (B)" {
		t.Fatalf("unexpected WhiteboardToggleTooltip across locales: zh=%q en=%q eo=%q",
			zh.WhiteboardToggleTooltip, en.WhiteboardToggleTooltip, eo.WhiteboardToggleTooltip)
	}
	if !strings.Contains(eo.WhiteboardToggleTooltip, "Ŝ") {
		t.Fatalf("Esperanto WhiteboardToggleTooltip missing expected diacritic: %q", eo.WhiteboardToggleTooltip)
	}
	if zh.TextFontStyleLabel != "打字字体" || en.TextFontStyleLabel != "Text Style" || eo.TextFontStyleLabel != "Tipara stilo" {
		t.Fatalf("unexpected TextFontStyleLabel across locales: zh=%q en=%q eo=%q",
			zh.TextFontStyleLabel, en.TextFontStyleLabel, eo.TextFontStyleLabel)
	}
	if zh.TextStyleHandwritingLabel != "手写体" || en.TextStyleHandwritingLabel != "Handwriting" || eo.TextStyleHandwritingLabel != "Manskribo" {
		t.Fatalf("unexpected TextStyleHandwritingLabel across locales: zh=%q en=%q eo=%q",
			zh.TextStyleHandwritingLabel, en.TextStyleHandwritingLabel, eo.TextStyleHandwritingLabel)
	}
	if zh.TextStylePrintLabel != "打印体" || en.TextStylePrintLabel != "Print" || eo.TextStylePrintLabel != "Presita" {
		t.Fatalf("unexpected TextStylePrintLabel across locales: zh=%q en=%q eo=%q",
			zh.TextStylePrintLabel, en.TextStylePrintLabel, eo.TextStylePrintLabel)
	}
	if zh.SurfaceThemeLabel != "外观材质" || en.SurfaceThemeLabel != "Surface Style" || eo.SurfaceThemeLabel != "Surfaca stilo" {
		t.Fatalf("unexpected SurfaceThemeLabel across locales: zh=%q en=%q eo=%q",
			zh.SurfaceThemeLabel, en.SurfaceThemeLabel, eo.SurfaceThemeLabel)
	}
	if zh.SurfaceFlatWhiteLabel != "平白" || en.SurfaceFlatWhiteLabel != "FlatWhite" || eo.SurfaceFlatWhiteLabel != "Plata blanko" {
		t.Fatalf("unexpected SurfaceFlatWhiteLabel across locales: zh=%q en=%q eo=%q",
			zh.SurfaceFlatWhiteLabel, en.SurfaceFlatWhiteLabel, eo.SurfaceFlatWhiteLabel)
	}
	if zh.SurfaceLiquidGlassLabel != "液态玻璃" || en.SurfaceLiquidGlassLabel != "Liquid Glass" || eo.SurfaceLiquidGlassLabel != "Likva vitro" {
		t.Fatalf("unexpected SurfaceLiquidGlassLabel across locales: zh=%q en=%q eo=%q",
			zh.SurfaceLiquidGlassLabel, en.SurfaceLiquidGlassLabel, eo.SurfaceLiquidGlassLabel)
	}
}
