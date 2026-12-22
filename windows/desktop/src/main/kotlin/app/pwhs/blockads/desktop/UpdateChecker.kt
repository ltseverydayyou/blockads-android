package app.pwhs.blockads.desktop

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runInterruptible
import kotlinx.serialization.json.Json
import java.awt.Desktop
import java.io.IOException
import java.net.URI
import java.net.http.HttpClient
import java.net.http.HttpRequest
import java.net.http.HttpResponse
import java.time.Duration

data class WindowsUpdate(
    val version: String,
    val name: String,
    val url: String,
    val changelog: String = "",
)

object UpdateChecker {
    val currentVersion: String get() = WindowsVersion.current
    private val releasesUrl = URI.create("https://api.github.com/repos/ltseverydayyou/blockads-android/releases")
    private val releaseTag = Regex("""windows-v?(\d+(?:\.\d+)*)""", RegexOption.IGNORE_CASE)
    private const val pageSize = 100
    private val json = Json { ignoreUnknownKeys = true }
    private val http = HttpClient.newBuilder().connectTimeout(Duration.ofSeconds(5)).build()

    internal suspend fun check(feed: URI = releasesUrl): Result<WindowsUpdate?> = try {
        Result.success(runInterruptible(Dispatchers.IO) { fetchNewest(feed) })
    } catch (error: CancellationException) {
        throw error
    } catch (error: Exception) {
        Result.failure(error)
    }

    private fun fetchNewest(feed: URI): WindowsUpdate? {
        var page = 1
        var newest: WindowsUpdate? = null
        do {
            val request = HttpRequest.newBuilder(URI.create("$feed?per_page=$pageSize&page=$page"))
                .timeout(Duration.ofSeconds(10))
                .header("Accept", "application/json")
                .header("User-Agent", "BlockAds-Windows/$currentVersion")
                .GET()
                .build()
            val response = http.send(request, HttpResponse.BodyHandlers.ofString())
            if (response.statusCode() != 200) throw IOException("GitHub returned HTTP ${response.statusCode()}")
            val releases = json.decodeFromString<List<WindowsRelease>>(response.body())
            val update = findUpdate(releases)
            if (update != null && (newest == null || compareVersions(update.version, newest.version) > 0)) {
                newest = update
            }
            page++
        } while (releases.size == pageSize)
        return newest
    }

    fun open(update: WindowsUpdate): Boolean = runCatching {
        if (!Desktop.isDesktopSupported()) return false
        val desktop = Desktop.getDesktop()
        if (!desktop.isSupported(Desktop.Action.BROWSE)) return false
        desktop.browse(URI.create(update.url))
    }.isSuccess

    internal fun findUpdate(releases: List<WindowsRelease>): WindowsUpdate? = releases
        .asSequence()
        .filterNot { it.draft || it.prerelease }
        .mapNotNull { release ->
            parseWindowsVersion(release.tag_name)?.let { version -> version to release }
        }
        .filter { (version, release) ->
            compareVersions(version, currentVersion) > 0 && release.assets.any {
                it.state == "uploaded" && (it.name == "BlockAds-Windows-Setup-v$version.exe" ||
                    it.name == "BlockAds-Windows-Portable-v$version.zip")
            }
        }
        .maxWithOrNull { a, b -> compareVersions(a.first, b.first) }
        ?.let { (version, release) ->
            WindowsUpdate(
                version,
                "BlockAds for Windows v$version",
                "https://github.com/ltseverydayyou/blockads-android/releases/tag/${release.tag_name.trim()}",
                release.body.orEmpty().trim().take(4000),
            )
        }

    internal fun parseWindowsVersion(tag: String): String? = releaseTag.matchEntire(tag.trim())
        ?.groupValues?.get(1)?.takeIf { version -> version.split('.').all { it.toIntOrNull() != null } }

    internal fun compareVersions(left: String, right: String): Int {
        val a = left.split('.').map(String::toInt)
        val b = right.split('.').map(String::toInt)
        for (i in 0 until maxOf(a.size, b.size)) {
            val cmp = a.getOrElse(i) { 0 }.compareTo(b.getOrElse(i) { 0 })
            if (cmp != 0) return cmp
        }
        return 0
    }
}
