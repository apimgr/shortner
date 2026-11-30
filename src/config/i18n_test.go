package config

import "testing"

func TestEmailLanguageUsesAvailableDefaultOrEnglishFallback(t *testing.T) {
	tests := []struct {
		name string
		cfg  I18N
		want string
	}{
		{
			name: "configured default when all languages are available",
			cfg:  I18N{DefaultLanguage: "fr"},
			want: "fr",
		},
		{
			name: "configured default when explicitly available",
			cfg:  I18N{DefaultLanguage: "de", AvailableLanguages: []string{"en", "de"}},
			want: "de",
		},
		{
			name: "English when configured default is unavailable",
			cfg:  I18N{DefaultLanguage: "de", AvailableLanguages: []string{"en", "fr"}},
			want: "en",
		},
		{
			name: "English when configured default is unsupported",
			cfg:  I18N{DefaultLanguage: "unsupported"},
			want: "en",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cfg.EmailLanguage(); got != tt.want {
				t.Fatalf("EmailLanguage() = %q, want %q", got, tt.want)
			}
		})
	}
}
