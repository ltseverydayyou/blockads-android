# BlockAds for Windows

Windows v2.0.0 follows upstream BlockAds Android v7.0.0. This repository incorporates upstream main through `2f9af788` (2026-10-17). The Android application remains the original upstream application. The Windows port uses its Material 3 design, animated home background, live chart cards, filter catalog, DNS engine, HTTPS filtering helpers, cosmetic assets, and scriptlet runtime.

## Build

From the repository root:

```powershell
powershell -ExecutionPolicy Bypass -File .\windows\build.ps1
```

The script pins the compatible Go toolchain, synchronizes bundled assets from the Android sources, tests and builds the backend, runs desktop tests, and creates the installer and portable ZIP in `windows/dist/`.

## Protection

| Feature | Windows implementation |
| --- | --- |
| Domain blocking and allow rules | Shared trie/Bloom engine; loopback IPv4/IPv6 UDP/TCP DNS, redirected with Windows NRPT |
| HTTP URL blocking | Local HTTP proxy, using upstream domain and ad-path rules |
| HTTPS URL blocking | Local CONNECT proxy and per-PC CA; enabled explicitly after certificate installation |
| Cosmetic CSS and scriptlets | Upstream injection and local asset server, using the current bundled and downloaded assets |
| App firewall | Windows Defender Firewall outbound executable rules on all profiles |
| Per-app web bypass | Native Windows TCP-table ownership lookup for connections to the local proxy |
| Themes, filter profiles, logs, startup, tray | Working Windows implementations |

Protection does not replace the physical adapter's DNS addresses or default network routes. DNS queries reach the local engine through NRPT. Web filtering uses Windows' native Internet Options API to configure the current user's proxy at `127.0.0.1:8755`. The API and DNS server are bound only to loopback. Privileged API requests require a random per-user session token; browser origins and unexpected host headers are rejected.

DNS applies to system resolver queries. HTTP/HTTPS filtering applies to applications that use the Windows proxy. Direct QUIC, custom DNS, independent proxy settings, and external VPNs can bypass parts of filtering. This port does not claim to inspect every application or remove every advertisement. It exposes no Android root, VPN permission, UID, battery, or notification controls.

## HTTPS setup

Pause protection, open **Settings → Web & HTTPS filtering**, install this PC's certificate, then enable HTTPS filtering and resume protection. The root and private key are generated locally under `%LOCALAPPDATA%\BlockAdsData\web_ca`; no shared root key is shipped. Certificate installation affects the current Windows user. Firefox may require its Windows certificate-trust option.

Banking, payment, sensitive and curated passthrough domains retain their original encrypted connection. Upstream server certificates are validated. Remove the local CA from the same screen after pausing protection. Pinned applications that cannot use interception can be added to web bypass.

## Application rules

Add the `.exe` that actually opens network connections under **Apps**. Enable the app firewall to enforce block rules while protection runs. Windows Defender Firewall must be enabled on all profiles; otherwise activation reports an error. Rules belong to the dedicated `BlockAds managed application rules` group and are removed when protection stops. Existing unrelated firewall rules are preserved.

**Bypass web filtering** skips proxy filtering for that executable. It does not bypass system-wide DNS rules or override an enabled firewall block. Use domain allow rules when a hostname needs to bypass DNS filtering.

## Recovery and saved data

Proxy configuration, including automatic configuration and discovery flags, is backed up before activation and restored on stop. A separate owner-aware watchdog recovers BlockAds proxy, NRPT, and firewall changes if the core crashes. A user or another program's subsequent proxy changes are preserved. Exiting from the tray stops the core; closing to the tray keeps protection running.

Settings, selected filters, rules, local logs, and compiled caches live under `%LOCALAPPDATA%\BlockAdsData`, outside the installer directory. Existing data is migrated from older Windows releases. Back up that folder before changing installations.

## Verification

```powershell
$env:GOTOOLCHAIN = 'go1.23.5'
go -C .\windows\core test ./...
$env:BLOCKADS_WINDOWS_INTEGRATION = '1'
go -C .\windows\core test -v -run 'TestWindowsFirewallEnforcement|TestClientExecutableAndWebBypass|TestSystemProxyActivationAndRecovery'
```

The integration tests temporarily apply and remove rules for their own test executable, verify outbound blocking and recovery, check native process attribution, and verify a proxy settings round trip. Run them elevated with protection stopped.

Original Android project: https://github.com/pass-with-high-score/blockads-android

Windows source and releases: https://gitlab.com/ltseverydayyou/blockads-android
