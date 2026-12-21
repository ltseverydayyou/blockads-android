package app.pwhs.blockads.desktop

import kotlinx.serialization.Serializable

@Serializable
internal data class WindowsRelease(
    val tag_name: String,
    val name: String = "",
    val upcoming_release: Boolean = false,
    val assets: ReleaseAssets = ReleaseAssets(),
)

@Serializable
internal data class ReleaseAssets(val links: List<ReleaseLink> = emptyList())

@Serializable
internal data class ReleaseLink(val name: String)
