package app.pwhs.blockads.desktop

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import java.nio.channels.AsynchronousCloseException
import kotlinx.coroutines.runInterruptible
import java.io.DataInputStream
import java.io.DataOutputStream
import java.io.IOException
import java.net.InetSocketAddress
import java.net.Socket
import java.nio.channels.FileChannel
import java.nio.channels.ServerSocketChannel
import java.nio.file.Files
import java.nio.file.Path
import java.nio.file.StandardOpenOption.CREATE
import java.nio.file.StandardOpenOption.WRITE
import java.util.UUID

internal class DesktopInstance private constructor(
    private val lockFile: FileChannel,
    private val server: ServerSocketChannel,
    private val endpoint: Path,
    private val secret: String,
) : AutoCloseable {
    suspend fun receive(): DesktopAction? = try {
        runInterruptible(Dispatchers.IO) {
        server.accept().use { connection ->
            try {
                val socket = connection.socket().apply { soTimeout = 750 }
                val input = DataInputStream(socket.getInputStream())
                if (input.readUTF() == secret) DesktopAction.fromArgument(input.readUTF()) else null
            } catch (_: IOException) {
                null
            }
        }
        }
    } catch (error: AsynchronousCloseException) {
        currentCoroutineContext().ensureActive()
        throw error
    }

    override fun close() {
        try {
            server.close()
            Files.deleteIfExists(endpoint)
        } finally {
            lockFile.close()
        }
    }

    companion object {
        private const val host = "127.0.0.1"

        fun acquire(action: DesktopAction): DesktopInstance? {
            val directory = Path.of(System.getenv("LOCALAPPDATA") ?: System.getProperty("user.home"), "BlockAdsData")
            Files.createDirectories(directory)
            val endpoint = directory.resolve("desktop.endpoint")
            val channel = FileChannel.open(directory.resolve("desktop.lock"), CREATE, WRITE)
            try {
                if (channel.tryLock() == null) {
                    channel.close()
                    forward(action, endpoint)
                    return null
                }
                val server = ServerSocketChannel.open()
                try {
                    server.bind(InetSocketAddress(host, 0))
                    val secret = UUID.randomUUID().toString()
                    Files.writeString(endpoint, "${server.socket().localPort}\n$secret")
                    return DesktopInstance(channel, server, endpoint, secret)
                } catch (error: Exception) {
                    server.close()
                    throw error
                }
            } catch (error: Exception) {
                channel.close()
                throw error
            }
        }

        private fun forward(action: DesktopAction, endpoint: Path) {
            repeat(20) {
                val address = try {
                    Files.readAllLines(endpoint)
                } catch (_: IOException) {
                    emptyList()
                }
                val port = address.firstOrNull()?.toIntOrNull()
                val secret = address.getOrNull(1)
                if (port != null && port in 1..65535 && !secret.isNullOrBlank()) {
                    Socket().use { socket ->
                        val connected = try {
                            socket.connect(InetSocketAddress(host, port), 300)
                            true
                        } catch (_: IOException) {
                            false
                        }
                        if (connected) {
                            val output = DataOutputStream(socket.getOutputStream())
                            output.writeUTF(secret)
                            output.writeUTF(action.argument)
                            output.flush()
                            return
                        }
                    }
                }
                Thread.sleep(100)
            }
            error("Could not send the shortcut to the running BlockAds window.")
        }
    }
}
