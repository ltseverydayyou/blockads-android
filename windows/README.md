# BlockAds for Windows

Windows v2.1.3 is based on BlockAds Android v7.2.2 (upstream commit c585fae8). It incorporates the newer shared Go filtering engine, IP/CIDR sidecars, updated filter catalog and cosmetic/scriptlet assets, and the newer Android-inspired adaptive Home, capsule navigation, filter categories and changelog UI. The desktop app continues to use native Windows DNS, proxy, and firewall controls.

The Windows port does not expose Android-only VPN permission/UID controls, Tailscale login or Taildrop, Android TV features, or Android's Storage Access Framework backup picker. Windows state files use flushed atomic writes and local last-good recovery for preferences, filter selections and rules instead; DNS history and network recovery credentials are not copied into these recovery files.

## Build

From the repository root:

```powershell
powershell -ExecutionPolicy Bypass -File .\windows\build.ps1
```

The script pins Go 1.26.11, tests and builds the backend with the bundled filters, runs desktop tests, and creates the installer, portable ZIP and SHA-256 integrity sidecars in `windows/dist/`.

## Updates and shortcuts

BlockAds checks the project's GitHub releases at startup. Select **Check for updates** in Settings, the taskbar menu, or the tray menu to run a check anytime. **View release** opens the Windows downloads in your browser.

The taskbar menu opens filter lists, rules, DNS logs, web filtering, and settings. The tray menu also shows the current protection status and lets you pause or resume protection.

Set the Windows and upstream versions in `windows/desktop/src/main/resources/blockads-version.properties`. The GitHub release job uses the installer version for the `windows-v<version>` release tag. The checker looks for a published Windows installer or portable ZIP on that release.

### Installer upgrade recovery

The downloadable Setup EXE now runs a native preflight before opening the normal Windows Installer wizard. It gracefully exits the desktop and DNS/proxy core, so no running Java runtime is replaced. It recognizes the registered BlockAds package (including its prior install directory) or a leftover default app image from an interrupted install. It temporarily renames the old dedicated BlockAds install folder before a major upgrade, copies only missing legacy preferences to the existing data folder, and verifies the installed version, launcher and complete bundled Java runtime before discarding a standard old image. If installation fails or is cancelled, the previous image is restored; unknown or legacy files in an old image are retained in a sibling recovery folder. Failed files are kept in a separate sibling folder for troubleshooting. The native MSI continues to own Windows' installed-app registration and shortcuts. Custom folders must be dedicated folders named BlockAds, rather than a shared parent directory.

User data remains in %LOCALAPPDATA%\BlockAdsData, outside the Java runtime and installer directory. Setup supports /quiet and /norestart for managed updates. If BlockAds cannot exit gracefully, setup stops instead of killing its network filter. Silent errors are recorded in BlockAdsData\setup-error.log. The wrapper runs Windows Installer directly with a detailed log at BlockAdsData\setup-msi.log. Every rebuilt package has its own MSI ProductCode, retains the stable UpgradeCode and explicitly supports replacement at the same visible version in the MSI rollback transaction. This avoids Windows Installer error 1638 and hidden nested-installer dialogs when an existing 2.1.3 installation receives a hotfix. Running the exact same installer again offers a dedicated repair: it stages the old app image and reinstalls the complete runtime into an empty directory, preserving or restoring the previous files if MSI fails. The application remains uninstallable through Windows Settings.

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

Proxy configuration, including automatic configuration and discovery flags, is backed up before activation and restored on stop. A separate owner-aware watchdog recovers BlockAds proxy, NRPT, and firewall changes if the core crashes. Since Windows can terminate both processes during shutdown or power loss, protection also registers two fail-open recovery tasks before changing network settings: a SYSTEM boot/logon task that removes only abandoned BlockAds NRPT/firewall rules, and a limited current-user logon task that restores the saved proxy configuration. Neither task starts protection. Process creation timestamps distinguish live protection from reused PIDs; the proxy backup is flushed before activation. Normal shutdown restores interception before stopping local listeners. If the recovery tasks cannot be registered, system protection is not enabled. A user or another program's subsequent proxy changes are preserved. In Settings, choose When I close the window: Keep running (minimize) or Fully exit and stop protection. Keep running hides to the notification area and falls back to minimizing on the taskbar if the tray is not available; a delayed tray never triggers an exit. Fully exit and the tray Exit action wait for confirmed restoration of Windows networking before closing the core. If restoration fails, the app remains open and reports the error. A detached watchdog and independent temporary periodic recovery tasks cover unexpected process loss; periodic tasks are removed after verified normal shutdown.

Settings, selected filters, rules, local logs, and compiled caches live under `%LOCALAPPDATA%\BlockAdsData`, outside the installer directory. Existing data is migrated from older Windows releases. Back up that folder before changing installations.

## Verification

```powershell
$env:GOTOOLCHAIN = 'go1.26.11'
go -C .\windows\core test ./...
$env:BLOCKADS_WINDOWS_INTEGRATION = '1'
go -C .\windows\core test -v -run 'TestWindowsFirewallEnforcement|TestClientExecutableAndWebBypass|TestSystemProxyActivationAndRecovery'
```

The integration tests temporarily apply and remove rules for their own test executable, verify outbound blocking and recovery, check native process attribution, and verify a proxy settings round trip. Run them elevated with protection stopped.

Original Android project: https://github.com/pass-with-high-score/blockads-android

Windows source and releases: https://github.com/ltseverydayyou/blockads-android
