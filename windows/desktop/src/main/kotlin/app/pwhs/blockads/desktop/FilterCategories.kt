package app.pwhs.blockads.desktop

// Category precedence follows Android 7.2.2's FilterCategoryTab. Windows has
// no persisted starred-list model, so provide an Enabled tab instead.
internal enum class DesktopFilterCategory(val title: String) {
    ALL("All"), ENABLED("Enabled"), ADS("Ads"), PRIVACY("Privacy"),
    SOCIAL("Social"), ANNOYANCES("Annoyances"), SECURITY("Security"),
    REGIONAL("Regional"), OTHER("Other"), CUSTOM("Custom")
}

internal fun FilterList.desktopCategory(): DesktopFilterCategory {
    if (!builtIn) return DesktopFilterCategory.CUSTOM
    val cat = category.lowercase()
    val name = name.lowercase()
    val url = url.lowercase()
    fun named(vararg words: String) = words.any { name.contains(it) }
    return when {
        cat == "annoyances" || named("annoyance", "cookie", "popup", "banner", "antiadblock", "anti-adblock", "anti adblock", "warning removal", "stevo's ai") ||
            url.contains("annoyance") || url.contains("cookiemonster") -> DesktopFilterCategory.ANNOYANCES
        cat == "security" || named("security", "malware", "phish", "tif", "urlhaus", "badware", "scam") -> DesktopFilterCategory.SECURITY
        cat == "privacy" || named("privacy", "tracking", "tracker", "peter lowe", "shortener", "anti-facebook") ||
            url.contains("easyprivacy") -> DesktopFilterCategory.PRIVACY
        cat == "social" || named("social") || url.contains("social") -> DesktopFilterCategory.SOCIAL
        cat == "regional" || named("abpvn", "hostsvn", "vietnam", "china", "chinese", "russia", "german", "japan", "korea", "french", "italian", "spanish", "dutch", "polish", "turk", "ukrain", "indonesia", "india") ||
            url.contains("abpvn") || url.contains("hostsvn") -> DesktopFilterCategory.REGIONAL
        cat == "other" || named("gambling", "porn", "adult", "ultimate", "pro++", "experimental", "font", "unblocking search") -> DesktopFilterCategory.OTHER
        else -> DesktopFilterCategory.ADS
    }
}

internal fun FilterList.matchesDesktopCategory(category: DesktopFilterCategory): Boolean = when(category) {
    DesktopFilterCategory.ALL -> true
    DesktopFilterCategory.ENABLED -> enabled
    else -> desktopCategory() == category
}