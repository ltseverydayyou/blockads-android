package app.pwhs.blockads.desktop

import com.sun.net.httpserver.HttpServer
import kotlinx.coroutines.runBlocking
import java.net.InetSocketAddress
import java.net.URI
import java.net.http.HttpClient
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertTrue

class CoreShutdownTest {
    private val http = HttpClient.newHttpClient()

    private fun server(status: Int, body: String, stopAfter: Boolean = false): HttpServer {
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        server.createContext("/shutdown") { exchange ->
            val bytes = body.toByteArray()
            exchange.sendResponseHeaders(status, bytes.size.toLong())
            exchange.responseBody.use { it.write(bytes) }
            exchange.close()
            if (stopAfter) Thread {
                Thread.sleep(150)
                server.stop(0)
            }.apply { isDaemon = true }.start()
        }
        server.start()
        return server
    }

    private fun uri(server: HttpServer) = URI("http://127.0.0.1:${server.address.port}")

    @Test fun successfulCleanupWaitsForCoreToStop() {
        val server = server(200, """{"ok":true}""", stopAfter = true)
        try {
            runBlocking { confirmCoreShutdown(uri(server), http, null, 2_000) }
        } finally { server.stop(0) }
    }

    @Test fun rejectedCleanupReportsBackendError() {
        val server = server(503, """{"error":"Network restoration failed"}""")
        try {
            val error = assertFailsWith<BackendException> {
                runBlocking { confirmCoreShutdown(uri(server), http, null, 2_000) }
            }
            assertEquals("Network restoration failed", error.message)
        } finally { server.stop(0) }
    }

    @Test fun acknowledgedButStillRunningDoesNotPermitExit() {
        val server = server(200, """{"ok":true}""")
        try {
            val error = assertFailsWith<BackendException> {
                runBlocking { confirmCoreShutdown(uri(server), http, null, 350) }
            }
            assertTrue(error.message.orEmpty().contains("did not finish shutting down"))
        } finally { server.stop(0) }
    }
}