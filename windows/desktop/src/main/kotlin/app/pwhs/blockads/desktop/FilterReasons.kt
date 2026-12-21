package app.pwhs.blockads.desktop

internal class FilterReasons(filters: List<FilterList>) {
    private val byId = filters.associateBy { it.id }

    private fun find(id: String): FilterList? = byId[id] ?: byId[id.substringBeforeLast(".rev-")]

    fun label(codes: String): String = codes.split(',').joinToString(", ") { code ->
        find(code)?.name ?: when (code) {
            "custom", "CUSTOM_RULE" -> "Custom domain rule"
            "filter_list" -> "Filter list"
            "security" -> "Security filter"
            "upstream_dns" -> "Upstream DNS"
            else -> code
        }
    }

    fun isSecurity(codes: String): Boolean = codes.split(',').any { code ->
        val filter = find(code)
        if (filter != null) filter.category.equals("SECURITY", ignoreCase = true) else code.contains("security", true)
    }
}
