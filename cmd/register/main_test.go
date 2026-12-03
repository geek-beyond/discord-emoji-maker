package main

import "testing"

func TestCommandPath(t *testing.T) {
	const app = "123456789012345678"
	const guild = "987654321098765432"
	cases := []struct {
		name, app, guild string
		global           bool
		want             string
		wantError        bool
	}{
		{"guild", app, guild, false, "applications/" + app + "/guilds/" + guild + "/commands", false},
		{"global", app, "", true, "applications/" + app + "/commands", false},
		{"missing application", "", guild, false, "", true},
		{"malformed application", "bad", guild, false, "", true},
		{"malformed guild", app, "bad", false, "", true},
		{"missing mode", app, "", false, "", true},
		{"conflicting modes", app, guild, true, "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := commandPath(tc.app, tc.guild, tc.global)
			if (err != nil) != tc.wantError || got != tc.want {
				t.Fatalf("commandPath() = %q, %v; want %q, wantError %v", got, err, tc.want, tc.wantError)
			}
		})
	}
}
