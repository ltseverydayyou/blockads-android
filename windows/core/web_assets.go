package blockadswin

import (
	"embed"
	"encoding/json"
	"strings"

	tunnel "github.com/nqmgaming/blockads-tunnel"
)

//go:embed assets/modules.json assets/adblock_cosmetic.css assets/https_passthrough.txt assets/*.js
var webAssets embed.FS

func assetText(name string) string {
	b, _ := webAssets.ReadFile("assets/" + name)
	return string(b)
}

func configureWebRules(e *tunnel.Engine) error {
	e.SetExtraPassthroughSuffixes(assetText("https_passthrough.txt"))
	e.SetScriptletsRuntime(assetText("adguard_scriptlets.js"))
	script, _ := json.Marshal(assetText("youtube_sanitizer.js"))
	modules := strings.ReplaceAll(assetText("modules.json"), `"youtube_sanitizer.js"`, string(script))
	return e.SetModulesConfig(modules)
}
