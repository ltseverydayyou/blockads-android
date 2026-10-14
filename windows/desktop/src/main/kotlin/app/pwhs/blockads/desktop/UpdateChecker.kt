package app.pwhs.blockads.desktop

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import java.awt.Desktop
import java.net.URI
import java.net.http.HttpClient
import java.net.http.HttpRequest
import java.net.http.HttpResponse
import java.time.Duration

@Serializable
private data class GitLabTag(
    val name: String,
)

data class WindowsUpdate(
    val version: String,
    val name: String,
    val url: String,
)

object UpdateChecker {
    const val currentVersion = "1.4.0"
    private const val releasesUrl = "https://gitlab.com/api/v4/projects/87649496/repository/tags?per_page=100"
    private val json = Json { ignoreUnknownKeys = true }
    private val http = HttpClient.newBuilder().connectTimeout(Duration.ofSeconds(5)).build()

    suspend fun check(): WindowsUpdate? = withContext(Dispatchers.IO) {
        runCatching {
            val request = HttpRequest.newBuilder(URI(releasesUrl))
                .timeout(Duration.ofSeconds(10))
                .header("Accept", "application/json")
                .header("User-Agent", "BlockAds-Windows/$currentVersion")
                .GET()
                .build()
            val response = http.send(request, HttpResponse.BodyHandlers.ofString())
            if (response.statusCode() !in 200..299) return@runCatching null
            json.decodeFromString<List<GitLabTag>>(response.body())
                .asSequence()
                .mapNotNull { tag ->
                    parseWindowsVersion(tag.name)?.let { version -> version to tag }
                }
                .filter { (version, _) -> compareVersions(version, currentVersion) > 0 }
                .maxWithOrNull { a, b -> compareVersions(a.first, b.first) }
                ?.let { (version, tag) ->
                    WindowsUpdate(
                        version,
                        "BlockAds for Windows v$version",
                        "https://gitlab.com/ltseverydayyou/blockads-android/-/tags/${tag.name}",
                    )
                }
        }.getOrNull()
    }

    fun open(update: WindowsUpdate) {
        if (!Desktop.isDesktopSupported()) return
        runCatching { Desktop.getDesktop().browse(URI(update.url)) }
    }

    internal fun parseWindowsVersion(tag: String): String? {
        val value = tag.trim().lowercase()
        return (when {
            value.startsWith("windows-v") -> value.removePrefix("windows-v")
            value.startsWith("windows-") -> value.removePrefix("windows-").removePrefix("v")
            else -> null
        })?.takeIf { it.matches(Regex("\\d+(?:\\.\\d+)*")) }
    }

    internal fun compareVersions(left: String, right: String): Int {
        val a = left.split('.').map { it.toIntOrNull() ?: 0 }
        val b = right.split('.').map { it.toIntOrNull() ?: 0 }
        val size = maxOf(a.size, b.size)
        for (i in 0 until size) {
            val av = a.getOrElse(i) { 0 }
            val bv = b.getOrElse(i) { 0 }
            if (av != bv) return av.compareTo(bv)
        }
        return 0
    }
}
