package theme

import "fmt"

// ThemeCSSVariables returns the semantic colors used by the generated API
// explorer stylesheets for dark, light, and automatic browser themes.
func ThemeCSSVariables() string {
	dark := ThemePaletteDark
	light := ThemePaletteLight
	return fmt.Sprintf(`:root{color-scheme:dark;%s}
html.theme-light{color-scheme:light;%s}
@media(prefers-color-scheme:light){html.theme-auto{color-scheme:light;%s}}
@media(prefers-color-scheme:dark){html.theme-auto{color-scheme:dark;%s}}`,
		paletteCSSVariables(dark), paletteCSSVariables(light), paletteCSSVariables(light), paletteCSSVariables(dark))
}

func paletteCSSVariables(palette ThemePalette) string {
	return fmt.Sprintf("--docs-bg:%s;--docs-bg-alt:%s;--docs-surface:%s;--docs-text:%s;--docs-muted:%s;--docs-border:%s;--docs-primary:%s;--docs-secondary:%s;--docs-accent:%s;--docs-success:%s;--docs-warning:%s;--docs-error:%s;--docs-info:%s",
		palette.Background, palette.SurfaceAlt, palette.Surface, palette.Foreground,
		palette.Muted, palette.Border, palette.Primary, palette.Secondary,
		palette.Accent, palette.Success, palette.Warning, palette.Error, palette.Info)
}
