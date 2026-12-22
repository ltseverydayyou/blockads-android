package app.pwhs.blockads.desktop

import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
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
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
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
    var exitError by remember { mutableStateOf<String?>(null) }
    var windowVisible by remember { mutableStateOf(initial != DesktopAction.ToggleProtection) }
    var focusRequest by remember { mutableIntStateOf(0) }

    fun openWindow() {
        windowVisible = true
        windowState.isMinimized = false
        focusRequest++
    }

    fun quit() {
        if (closing) return
        if (state.loading || state.busy || state.status.starting) {
            openWindow()
            exitError = "BlockAds is still working. Please wait until it finishes, then try exiting again."
            return
        }
        closing = true
        state.busy = true
        scope.launch {
            try {
                BackendClient.shutdown()
                runCatching { TrayManager.remove() }.onFailure { logDesktopFailure("tray", it) }
                exitApplication()
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                openWindow()
                exitError = error.message ?: "Could not safely stop BlockAds."
            } finally {
                closing = false
                state.busy = false
            }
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

    fun ensureTray(): Boolean {
        trayReady = runCatching {
            TrayManager.install({ darkTheme }) { action -> scope.launch { perform(action) } }
        }.onFailure { logDesktopFailure("tray", it) }.getOrDefault(false)
        return trayReady
    }

    fun requestClose() {
        if (closing) return
        val keepRunning = state.loading || state.settings.minimizeToTray
        when (windowCloseAction(state.settings.minimizeToTray, keepRunning && ensureTray(), state.loading)) {
            WindowCloseAction.HideToTray -> {
                windowVisible = false
                windowState.isMinimized = false
            }
            WindowCloseAction.MinimizeToTaskbar -> {
                windowVisible = true
                windowState.isMinimized = true
            }
            WindowCloseAction.Exit -> quit()
        }
    }

    LaunchedEffect(windowState.isMinimized, state.settings.minimizeToTray, trayReady) {
        if (windowState.isMinimized && windowVisible && !closing &&
            (state.loading || state.settings.minimizeToTray) && ensureTray()) {
            windowVisible = false
            windowState.isMinimized = false
        }
    }

    LaunchedEffect(windowVisible) {
        while (!windowVisible && isActive) {
            delay(3_000)
            if (!ensureTray()) {
                windowVisible = true
                windowState.isMinimized = true
            }
        }
    }

    LaunchedEffect(Unit) {
        runCatching { JumpListManager.install() }.onFailure { logDesktopFailure("jumplist", it) }
        if (!ensureTray() && !windowVisible) {
            windowVisible = true
            windowState.isMinimized = true
        }
    }

    val trayStatus = TrayStatus.from(state.status, state.loading, state.busy)
    LaunchedEffect(trayStatus) { TrayManager.update(trayStatus) }

    LaunchedEffect(Unit) {
        if (initial != DesktopAction.CheckForUpdates) launch { state.checkForUpdate() }
        state.initialize()
        if (initial != DesktopAction.Open) perform(initial)
        while (isActive) instance.receive()?.let(::perform)
    }

    Window(
        onCloseRequest = ::requestClose,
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
                exitError?.let { message ->
                    AlertDialog(
                        onDismissRequest = { exitError = null },
                        title = { Text("Could not exit BlockAds") },
                        text = { Text(message) },
                        confirmButton = { TextButton(onClick = { exitError = null }) { Text("OK") } },
                    )
                }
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
