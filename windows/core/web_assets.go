package blockadswin

import (
	"embed"
	"encoding/json"
	"strings"

	tunnel "github.com/nqmgaming/blockads-tunnel"
)

//go:embed assets/browser_rules.json assets/adblock_cosmetic.css assets/https_passthrough.txt assets/*.js
var webAssets embed.FS

func assetText(name string)string {b,_:=webAssets.ReadFile("assets/"+name);return string(b)}

func configureWebRules(e *tunnel.Engine) {
	var rules struct {AdPathPatterns []string `json:"adPathPatterns"`}
	_=json.Unmarshal([]byte(assetText("browser_rules.json")),&rules)
	e.SetAdPathPatterns(strings.Join(rules.AdPathPatterns,"\n"))
	e.SetExtraPassthroughSuffixes(assetText("https_passthrough.txt"))
	e.SetScriptletsRuntime(assetText("adguard_scriptlets.js")+"\n;\n"+assetText("youtube_sanitizer.js"))
}
