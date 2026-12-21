package app.pwhs.blockads.desktop

internal enum class DesktopAction(val argument: String, val label: String) {
    Open("--open", "Open BlockAds"),
    ToggleProtection("--toggle", "Toggle protection"),
    Filters("--filters", "Filter lists"),
    Rules("--rules", "Domain rules"),
    Apps("--apps", "App rules"),
    Logs("--logs", "DNS logs"),
    Web("--web", "Web filtering"),
    Settings("--settings", "Settings"),
    CheckForUpdates("--check-for-updates", "Check for updates"),
    Exit("--exit", "Exit and stop protection");

    companion object {
        fun fromArgument(arg: String): DesktopAction? = entries.firstOrNull { it.argument.equals(arg, ignoreCase = true) }
    }
}
