package app.pwhs.blockads.desktop

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class FilterCategoriesTest {
    @Test fun categoriesMatchAndroidSemantics() {
        val categories = mapOf(
            "EasyList" to DesktopFilterCategory.ADS,
            "EasyPrivacy" to DesktopFilterCategory.PRIVACY,
            "Cookie Annoyances" to DesktopFilterCategory.ANNOYANCES,
            "ABPVN" to DesktopFilterCategory.REGIONAL,
            "Social Media" to DesktopFilterCategory.SOCIAL,
            "URLHaus Malware" to DesktopFilterCategory.SECURITY,
            "Gambling" to DesktopFilterCategory.OTHER,
        )
        categories.forEach { (name, expected) ->
            assertEquals(expected, FilterList(name, name, builtIn = true).desktopCategory())
        }
        val custom = FilterList("custom", "Custom malware", category = "SECURITY")
        assertEquals(DesktopFilterCategory.CUSTOM, custom.desktopCategory())
        assertTrue(custom.matchesDesktopCategory(DesktopFilterCategory.ENABLED))
        assertFalse(custom.copy(enabled = false).matchesDesktopCategory(DesktopFilterCategory.ENABLED))
        assertTrue(custom.copy(enabled = false).matchesDesktopCategory(DesktopFilterCategory.ALL))
    }
}