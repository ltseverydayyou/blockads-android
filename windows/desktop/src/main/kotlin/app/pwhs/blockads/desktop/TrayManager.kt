package app.pwhs.blockads.desktop

import java.awt.EventQueue
import java.awt.SystemTray
import java.awt.Toolkit
import java.awt.TrayIcon
import java.awt.event.MouseAdapter
import java.awt.event.MouseEvent

internal object TrayManager {
    private var icon: TrayIcon? = null
    private var menu: TrayMenu? = null
    private var status = TrayStatus("Connecting to BlockAds…", false, false)

    fun install(darkTheme: () -> Boolean, onAction: (DesktopAction) -> Unit): Boolean {
        if (!SystemTray.isSupported()) return false
        onEventQueue {
            val systemTray = SystemTray.getSystemTray()
            if (icon != null && systemTray.trayIcons.contains(icon)) return@onEventQueue
            icon = null
            val imageUrl = checkNotNull(TrayManager::class.java.getResource("/tray.png"))
            val image = Toolkit.getDefaultToolkit().getImage(imageUrl)
            val tray = TrayIcon(image, "BlockAds · ${status.label}").apply {
                isImageAutoSize = true
                addActionListener { onAction(DesktopAction.Open) }
                addMouseListener(object : MouseAdapter() {
                    override fun mouseReleased(event: MouseEvent) {
                        if (event.button != MouseEvent.BUTTON3 && !event.isPopupTrigger) return
                        menu?.dispose()
                        menu = TrayMenu(event.point, darkTheme(), status, onAction).apply { isVisible = true }
                    }
                })
            }
            systemTray.add(tray)
            icon = tray
        }
        return true
    }

    fun update(next: TrayStatus) = onEventQueue {
        status = next
        icon?.toolTip = "BlockAds · ${next.label}"
        menu?.takeIf { it.isVisible }?.update(next)
    }

    fun showError(text: String) = onEventQueue {
        icon?.displayMessage("BlockAds", text, TrayIcon.MessageType.ERROR)
    }

    fun remove() = onEventQueue {
        menu?.dispose()
        menu = null
        icon?.let { SystemTray.getSystemTray().remove(it) }
        icon = null
    }

    private fun onEventQueue(action: () -> Unit) {
        if (EventQueue.isDispatchThread()) action() else EventQueue.invokeAndWait(action)
    }
}

internal data class TrayStatus(val label: String, val active: Boolean, val canToggle: Boolean) {
    companion object {
        fun from(status: Status, loading: Boolean, busy: Boolean): TrayStatus {
            val label = when {
                loading -> "Connecting to BlockAds…"
                status.starting -> "Starting protection…"
                status.pausedTrusted -> "Paused on trusted network"
                status.running -> "Protection on"
                status.version.isBlank() -> "Core unavailable"
                status.error.isNotBlank() -> "Protection unavailable"
                else -> "Protection off"
            }
            return TrayStatus(label, status.running, !loading && !busy && !status.starting)
        }
    }
}
