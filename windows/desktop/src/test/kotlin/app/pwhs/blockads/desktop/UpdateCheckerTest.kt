package app.pwhs.blockads.desktop

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class UpdateCheckerTest {
    private fun release(version: String, upcoming: Boolean = false, installer: Boolean = true) = WindowsRelease(
        tag_name = "windows-v$version",
        upcoming_release = upcoming,
        assets = ReleaseAssets(if (installer) listOf(ReleaseLink("BlockAds-Windows-Setup-v$version.exe")) else emptyList()),
    )

    @Test
    fun selectsNewestPublishedWindowsInstaller() {
        val update = UpdateChecker.findUpdate(listOf(release("2.5.0"), release("2.10.0"), release("2.6.0")))
        assertEquals("2.10.0", update?.version)
        assertEquals("https://gitlab.com/ltseverydayyou/blockads-android/-/releases/windows-v2.10.0", update?.url)
    }

    @Test
    fun ignoresUnpublishedAndUpcomingBuilds() {
        assertNull(UpdateChecker.findUpdate(listOf(release("1.9.0", installer = false), release("2.0.0", upcoming = true))))
    }

    @Test
    fun ignoresCurrentAndPrereleaseVersions() {
        assertNull(UpdateChecker.findUpdate(listOf(release(UpdateChecker.currentVersion), release("9.0.0-beta"))))
        assertEquals(0, UpdateChecker.compareVersions("1.4", "1.4.0"))
        assertEquals("1.4.1", UpdateChecker.parseWindowsVersion("windows-v1.4.1"))
        assertNull(UpdateChecker.parseWindowsVersion("v9.0.0"))
    }
}
