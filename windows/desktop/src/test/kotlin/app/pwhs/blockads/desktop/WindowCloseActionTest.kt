package app.pwhs.blockads.desktop

import kotlin.test.Test
import kotlin.test.assertEquals

class WindowCloseActionTest {
    @Test fun closePolicy() {
        for (trayReady in listOf(false, true)) {
            val minimize = if (trayReady) WindowCloseAction.HideToTray else WindowCloseAction.MinimizeToTaskbar
            assertEquals(minimize, windowCloseAction(true, trayReady, false))
            assertEquals(minimize, windowCloseAction(true, trayReady, true))
            assertEquals(minimize, windowCloseAction(false, trayReady, true))
            assertEquals(WindowCloseAction.Exit, windowCloseAction(false, trayReady, false))
        }
    }
}