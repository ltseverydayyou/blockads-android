package app.pwhs.blockads.desktop

import java.util.Properties

internal object WindowsVersion {
    private val properties = Properties().apply {
        val resource = checkNotNull(WindowsVersion::class.java.getResourceAsStream("/blockads-version.properties"))
        resource.use { load(it) }
    }
    val current: String = checkNotNull(properties.getProperty("version"))
    val upstream: String = checkNotNull(properties.getProperty("upstreamVersion"))
}
