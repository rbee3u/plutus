package config

import "testing"

func TestTelegramProxyDefaultsToDirect(t *testing.T) {
	t.Parallel()

	cfg, err := Load(Options{
		EnvFile:   "empty.env",
		LookupEnv: envMap(nil),
		ReadFile:  filesMap(map[string]string{"empty.env": ""}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Telegram.Proxy.Mode != "direct" {
		t.Fatalf("telegram proxy default: %q", cfg.Telegram.Proxy.Mode)
	}
}

func TestTelegramProxyValidation(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{name: "direct", body: "[telegram.proxy]\nmode = \"direct\"\n"},
		{name: "proxy with url", body: "[telegram.proxy]\nmode = \"proxy\"\nurl = \"http://127.0.0.1:8080\"\n"},
		{name: "proxy without url", body: "[telegram.proxy]\nmode = \"proxy\"\n", wantErr: true},
		{name: "unknown mode", body: "[telegram.proxy]\nmode = \"auto\"\n", wantErr: true},
		{name: "credentials rejected", body: "[telegram.proxy]\nmode = \"proxy\"\nurl = \"http://user:pass@127.0.0.1:8080\"\n", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := Load(Options{
				Path:      "plutus.toml",
				LookupEnv: envMap(nil),
				ReadFile:  filesMap(map[string]string{"plutus.toml": tc.body}),
			})
			if tc.wantErr && err == nil {
				t.Fatal("expected an error")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
