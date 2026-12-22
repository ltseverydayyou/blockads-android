//go:build windows && installer_payload

package main

import _ "embed"

//go:embed payload.exe
var payload []byte
