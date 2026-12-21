package config

import "testing"

func TestConsoleAvatarPolicyRegistry(t *testing.T) {
	def, ok := SettingInfo("admin.avatar-policy")
	if !ok || def.Bootstrap || def.Sensitive || def.RequiresRestart || !def.Active {
		t.Fatalf("unexpected presentation preference definition: %+v", def)
	}
	var cfg Config
	for _, value := range []string{"none", "recommend", "required"} {
		if err := ApplySettingValue(&cfg, "admin.avatar-policy", value); err != nil {
			t.Fatal(err)
		}
		if cfg.Admin.AvatarPolicy != value {
			t.Fatal("unexpected preference value")
		}
	}
	for _, value := range []string{"", "true", "unknown", "Required"} {
		if ValidateSettingValue("admin.avatar-policy", value) == nil {
			t.Fatalf("invalid preference accepted: %q", value)
		}
	}
}
