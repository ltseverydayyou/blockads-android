package app.pwhs.blockads.desktop

import com.sun.net.httpserver.HttpServer
import kotlinx.coroutines.runBlocking
import java.net.InetSocketAddress
import java.net.URI
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

class UpdateCheckerTest {
    private fun release(version: String, draft: Boolean = false, prerelease: Boolean = false, artifact: String? = "Setup-v$version.exe") =
        WindowsRelease(
            tag_name = "windows-v$version",
            draft = draft,
            prerelease = prerelease,
            assets = listOfNotNull(artifact?.let { ReleaseAsset("BlockAds-Windows-$it", "uploaded") }),
        )

    @Test
    fun selectsNewestPublishedWindowsBuild() {
        val update = UpdateChecker.findUpdate(
            listOf(release("90.5.0"), release("90.10.0", artifact = "Portable-v90.10.0.zip"), release("90.6.0")),
        )
        assertEquals("90.10.0", update?.version)
        assertEquals("https://github.com/ltseverydayyou/blockads-android/releases/tag/windows-v90.10.0", update?.url)
    }

    @Test
    fun preservesMultilineReleaseNotesForTheHomeBanner() {
        val notes = "- New home layout\n- Updated DNS filters"
        val update = UpdateChecker.findUpdate(listOf(release("90.20.0").copy(body = notes)))
        assertEquals(notes, update?.changelog)
        assertEquals("", UpdateChecker.findUpdate(listOf(release("90.20.0").copy(body = null)))?.changelog)
    }

    @Test
    fun ignoresDraftsAndPrereleases() {
        assertNull(UpdateChecker.findUpdate(listOf(release("90.0.1", artifact = null), release("90.0.2", draft = true), release("90.0.3", prerelease = true))))
    }

    @Test
    fun ignoresCurrentAndPrereleaseVersions() {
        assertNull(UpdateChecker.findUpdate(listOf(release(UpdateChecker.currentVersion), release("90.0.0-beta"))))
        assertEquals(0, UpdateChecker.compareVersions("1.4", "1.4.0"))
        assertEquals("1.4.1", UpdateChecker.parseWindowsVersion("windows-v1.4.1"))
        assertNull(UpdateChecker.parseWindowsVersion("v90.0.0"))
        assertNull(UpdateChecker.parseWindowsVersion("windows-v999999999999.0.0"))
    }

    @Test
    fun looksPastTheFirstPageAndReportsUnavailableFeeds() {
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        server.createContext("/releases") { exchange ->
            val firstPage = exchange.requestURI.query.endsWith("&page=1")
            val body = if (firstPage) {
                List(100) { """{"tag_name":"v90.0.$it"}""" }.joinToString(",", "[", "]")
            } else {
                """[{"tag_name":"windows-v90.0.0","assets":[{"name":"BlockAds-Windows-Setup-v90.0.0.exe","state":"uploaded","size":12345}]}]"""
            }.toByteArray()
            exchange.sendResponseHeaders(200, body.size.toLong())
            exchange.responseBody.use { it.write(body) }
        }
        server.createContext("/unavailable") { exchange ->
            exchange.sendResponseHeaders(503, -1)
            exchange.close()
        }
        server.start()
        try {
            val base = "http://127.0.0.1:${server.address.port}"
            runBlocking {
                assertEquals("90.0.0", UpdateChecker.check(URI.create("$base/releases")).getOrThrow()?.version)
                assertTrue(UpdateChecker.check(URI.create("$base/unavailable")).isFailure)
            }
        } finally {
            server.stop(0)
        }
    }
}
