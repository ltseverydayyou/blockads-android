package app.pwhs.blockads.desktop

import kotlinx.serialization.Serializable

@Serializable
internal data class WindowsRelease(
    val tag_name: String,
    val draft: Boolean = false,
    val prerelease: Boolean = false,
    val assets: List<ReleaseAsset> = emptyList(),
    val body: String? = null,
)

@Serializable
internal data class ReleaseAsset(val name: String, val state: String)
