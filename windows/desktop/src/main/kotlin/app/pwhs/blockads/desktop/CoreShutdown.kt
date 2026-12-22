package app.pwhs.blockads.desktop

import kotlinx.coroutines.delay
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import java.io.IOException
import java.net.ConnectException
import java.net.InetSocketAddress
import java.net.Socket
import java.net.URI
import java.net.http.HttpClient
import java.net.http.HttpRequest
import java.net.http.HttpResponse
import java.time.Duration

// An acknowledged shutdown means network settings were restored by the core.
// Only close the desktop after the acknowledged core stops accepting connections.
internal suspend fun confirmCoreShutdown(base: URI, http: HttpClient, token: String?, waitMillis: Long = 30_000) {
    val builder = HttpRequest.newBuilder(base.resolve("/shutdown"))
        .timeout(Duration.ofSeconds(90))
        .POST(HttpRequest.BodyPublishers.noBody())
    if (!token.isNullOrBlank()) builder.header("Authorization", "Bearer $token")
    val response = try {
        http.send(builder.build(), HttpResponse.BodyHandlers.ofString())
    } catch (error: IOException) {
        throw BackendException("Could not confirm that BlockAds restored your network settings. Keep BlockAds open and try exiting again.")
    }
    if (response.statusCode() !in 200..299) {
        val detail = runCatching {
            Json.parseToJsonElement(response.body()).jsonObject["error"]?.jsonPrimitive?.content
        }.getOrNull()
        throw BackendException(detail ?: "Could not restore network settings (HTTP ${response.statusCode()}). Try exiting again.")
    }
    val deadline = System.nanoTime() + waitMillis * 1_000_000
    var closedChecks = 0
    while (System.nanoTime() < deadline) {
        val closed = try {
            Socket().use { it.connect(InetSocketAddress(base.host, base.port), 250) }
            false
        } catch (_: ConnectException) {
            true
        } catch (_: IOException) {
            false
        }
        closedChecks = if (closed) closedChecks + 1 else 0
        if (closedChecks >= 2) return
        delay(100)
    }
    throw BackendException("Network settings were restored, but the filtering engine did not finish shutting down. Wait a moment and try again.")
}