package app.pwhs.blockads.desktop

import androidx.compose.foundation.layout.*
import androidx.compose.ui.Alignment
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Apps
import androidx.compose.material3.NavigationRail
import androidx.compose.material3.NavigationRailItemDefaults
import androidx.compose.material3.NavigationRailItem
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay

enum class RootTab(val label: String, val icon: ImageVector) {
    Home("Home", BlockAdsIcons.Home),
    Filters("Filters", BlockAdsIcons.Shield),
    DomainRules("Rules", BlockAdsIcons.Crown),
    Applications("Apps", Icons.Default.Apps),
    Settings("Settings", BlockAdsIcons.Settings),
}

enum class DetailPage { Logs, Statistics, Profiles, Web }

@Composable
fun BlockAdsDesktopApp(state: DesktopState) {
    var currentTab by remember { mutableStateOf(RootTab.Home) }
    var detail by remember { mutableStateOf<DetailPage?>(null) }
    val snackbar = remember { SnackbarHostState() }

    LaunchedEffect(Unit) { state.initialize() }
    LaunchedEffect(Unit) { state.checkForUpdate() }
    LaunchedEffect(Unit) {
        var refreshTick = 0
        while (true) {
            delay(1500)
            if (!state.loading && !state.busy) runCatching {
                state.refreshStatus()
                if (++refreshTick % 20 == 0 || currentTab == RootTab.Filters) state.refreshFilters()
                if (currentTab == RootTab.Home || detail == DetailPage.Logs || detail == DetailPage.Statistics) state.refreshLogs()
            }.onFailure { state.status = Status(); state.message = "BlockAds backend disconnected. Reopen the app to reconnect." }
        }
    }
    LaunchedEffect(state.message) {
        state.message?.let { snackbar.showSnackbar(it); state.message = null }
    }

    state.availableUpdate?.let { update ->
        AlertDialog(
            onDismissRequest = { state.availableUpdate = null },
            title = { Text("BlockAds update available") },
            text = { Text("${update.name} is available. You are currently using Windows v${UpdateChecker.currentVersion}.") },
            confirmButton = {
                Button(onClick = {
                    UpdateChecker.open(update)
                    state.availableUpdate = null
                }) { Text("Download update") }
            },
            dismissButton = {
                TextButton(onClick = { state.availableUpdate = null }) { Text("Later") }
            },
        )
    }

    if (state.loading) {
        androidx.compose.foundation.layout.Box(
            modifier = Modifier,
            contentAlignment = androidx.compose.ui.Alignment.Center,
        ) { CircularProgressIndicator(color = MaterialTheme.colorScheme.primary) }
        return
    }

    BoxWithConstraints(Modifier.fillMaxSize()) {
    val wide = maxWidth >= 840.dp
    Scaffold(
        snackbarHost = { SnackbarHost(snackbar) },
        bottomBar = {
            if (detail == null && !wide) {
                NavigationBar(containerColor = MaterialTheme.colorScheme.surface) {
                    RootTab.entries.forEach { tab ->
                        NavigationBarItem(
                            selected = currentTab == tab,
                            onClick = { currentTab = tab },
                            icon = { Icon(tab.icon, tab.label, Modifier.size(24.dp)) },
                            label = if (state.settings.showNavigationLabels) { { Text(tab.label) } } else null,
                            alwaysShowLabel = state.settings.showNavigationLabels,
                            colors = NavigationBarItemDefaults.colors(
                                selectedIconColor = MaterialTheme.colorScheme.primary,
                                selectedTextColor = MaterialTheme.colorScheme.primary,
                                indicatorColor = MaterialTheme.colorScheme.primary.copy(alpha = 0.12f),
                            ),
                        )
                    }
                }
            }
        },
    ) { padding ->
      Row(Modifier.fillMaxSize()) {
        if (wide) NavigationRail(containerColor = MaterialTheme.colorScheme.surface) {
            Spacer(Modifier.height(20.dp))
            Icon(BlockAdsIcons.Shield, "BlockAds", tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(32.dp))
            Text("BlockAds", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.Bold)
            Spacer(Modifier.height(28.dp))
            RootTab.entries.forEach { tab ->
                NavigationRailItem(
                    selected = currentTab == tab && detail == null,
                    colors = NavigationRailItemDefaults.colors(selectedIconColor = MaterialTheme.colorScheme.primary, selectedTextColor = MaterialTheme.colorScheme.primary, indicatorColor = MaterialTheme.colorScheme.primary.copy(alpha = 0.12f)),
                    onClick = { detail = null; currentTab = tab },
                    icon = { Icon(tab.icon, tab.label, Modifier.size(24.dp)) },
                    label = if (state.settings.showNavigationLabels) { { Text(tab.label) } } else null,
                    alwaysShowLabel = state.settings.showNavigationLabels,
                )
                Spacer(Modifier.height(8.dp))
            }
        }
        Box(Modifier.weight(1f).fillMaxHeight()) {
        when (detail) {
            DetailPage.Logs -> LogsScreen(state, padding, onBack = { detail = null })
            DetailPage.Statistics -> StatisticsScreen(state, padding, onBack = { detail = null })
            DetailPage.Profiles -> ProfilesScreen(state, padding, onBack = { detail = null })
            DetailPage.Web -> WebScreen(state, padding, onBack = { detail = null })
            null -> when (currentTab) {
                RootTab.Home -> HomeScreen(
                    state = state,
                    padding = padding,
                    onLogs = { detail = DetailPage.Logs },
                    onStatistics = { detail = DetailPage.Statistics },
                    onProfiles = { detail = DetailPage.Profiles },
                    onWeb = { detail = DetailPage.Web },
                )
                RootTab.Filters -> FiltersScreen(state, padding)
                RootTab.DomainRules -> DomainRulesScreen(state, padding)
                RootTab.Applications -> ApplicationsScreen(state, padding)
                RootTab.Settings -> SettingsScreen(state, padding, onOpenFilters = { currentTab = RootTab.Filters }, onWeb = { detail = DetailPage.Web }, onApps = { currentTab = RootTab.Applications })
            }
        }
    }
}
    }
    }
    }
