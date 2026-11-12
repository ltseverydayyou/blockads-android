package app.pwhs.blockads.desktop

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.graphics.vector.rememberVectorPainter
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Window
import androidx.compose.ui.window.application
import androidx.compose.ui.window.rememberWindowState
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import java.io.File

fun main(args: Array<String>) {
    val initial = args.firstNotNullOfOrNull(DesktopAction::fromArgument) ?: DesktopAction.Open
    val instance = DesktopInstance.acquire(initial) ?: return
    instance.use {
        if (initial != DesktopAction.Exit) runDesktop(instance, initial)
    }
}

private fun runDesktop(instance: DesktopInstance, initial: DesktopAction) = application {
    val state = remember { DesktopState() }
    val windowState = rememberWindowState(width = 1080.dp, height = 820.dp)
    val scope = rememberCoroutineScope()
    val darkTheme by rememberUpdatedState(blockAdsDarkTheme(state.settings.themeMode))
    var closing by remember { mutableStateOf(false) }
    var trayReady by remember { mutableStateOf(false) }
    var windowVisible by remember { mutableStateOf(initial != DesktopAction.ToggleProtection) }
    var focusRequest by remember { mutableIntStateOf(0) }

    fun openWindow() {
        windowVisible = true
        windowState.isMinimized = false
        focusRequest++
    }

    fun quit() {
        if (closing) return
        closing = true
        scope.launch {
            runCatching { BackendClient.shutdown() }
            TrayManager.remove()
            exitApplication()
        }
    }

    fun perform(action: DesktopAction) {
        if (closing) return
        when (action) {
            DesktopAction.Open -> openWindow()
            DesktopAction.Exit -> quit()
            DesktopAction.ToggleProtection -> scope.launch {
                if (state.loading || state.busy || state.status.starting) return@launch
                state.toggleProtection()
                if (!windowVisible) state.message?.let(TrayManager::showError)
            }
            else -> {
                state.navigate(action)
                openWindow()
                if (action == DesktopAction.CheckForUpdates) scope.launch { state.checkForUpdate() }
            }
        }
    }

    LaunchedEffect(windowState.isMinimized, state.settings.minimizeToTray, trayReady) {
        if (windowState.isMinimized && state.settings.minimizeToTray && trayReady) {
            windowVisible = false
            windowState.isMinimized = false
        }
    }

    LaunchedEffect(Unit) {
        runCatching { JumpListManager.install() }.onFailure { logDesktopFailure("jumplist", it) }
        trayReady = runCatching { TrayManager.install({ darkTheme }, ::perform) }
            .onFailure { logDesktopFailure("tray", it) }.getOrDefault(false)
        if (!trayReady) windowVisible = true
    }

    val trayStatus = TrayStatus.from(state.status, state.loading, state.busy)
    LaunchedEffect(trayStatus) { TrayManager.update(trayStatus) }

    LaunchedEffect(Unit) {
        if (initial != DesktopAction.CheckForUpdates) launch { state.checkForUpdate() }
        state.initialize()
        perform(initial)
        while (isActive) instance.receive()?.let(::perform)
    }

    Window(
        onCloseRequest = {
            if (state.settings.minimizeToTray && trayReady) windowVisible = false else quit()
        },
        visible = windowVisible,
        title = "BlockAds",
        icon = rememberVectorPainter(BlockAdsIcons.Shield),
        state = windowState,
    ) {
        LaunchedEffect(focusRequest) {
            if (focusRequest > 0 && windowVisible) {
                window.toFront()
                window.requestFocus()
            }
        }
        BlockadsTheme(state.settings.themeMode, state.settings.accentColor) {
            Surface(color = MaterialTheme.colorScheme.background) {
                BlockAdsDesktopApp(state, windowVisible)
            }
        }
    }
}

private fun logDesktopFailure(name: String, error: Throwable) {
    runCatching {
        val base = System.getenv("LOCALAPPDATA") ?: "."
        File(base, "BlockAds/$name.log").apply {
            parentFile?.mkdirs()
            writeText(error.stackTraceToString())
        }
    }
}
