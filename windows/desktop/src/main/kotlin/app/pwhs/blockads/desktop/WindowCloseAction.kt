package app.pwhs.blockads.desktop

internal enum class WindowCloseAction { HideToTray, MinimizeToTaskbar, Exit }

// Never exit just because the tray is unavailable, or before settings are loaded.
internal fun windowCloseAction(keepRunning: Boolean, trayReady: Boolean, initializing: Boolean): WindowCloseAction =
    when {
        !keepRunning && !initializing -> WindowCloseAction.Exit
        trayReady -> WindowCloseAction.HideToTray
        else -> WindowCloseAction.MinimizeToTaskbar
    }