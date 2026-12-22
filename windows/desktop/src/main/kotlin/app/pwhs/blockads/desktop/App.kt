package app.pwhs.blockads.desktop

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.spring
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Apps
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.CancellationException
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
fun BlockAdsDesktopApp(state: DesktopState, windowVisible: Boolean) {
    val snackbar = remember { SnackbarHostState() }

    LaunchedEffect(windowVisible) {
        var refreshTick = 0
        while (true) {
            delay(if (windowVisible) 1500 else 5000)
            if (!state.loading && !state.busy) try {
                state.refreshStatus()
                refreshTick++
                if (windowVisible) {
                    if (refreshTick % 20 == 0 || state.currentTab == RootTab.Filters) state.refreshFilters()
                    val liveDetails = state.detail == DetailPage.Logs || state.detail == DetailPage.Statistics
                    val homeDue = state.currentTab == RootTab.Home && state.detail == null && (refreshTick == 1 || refreshTick % 4 == 0)
                    if (liveDetails || homeDue) state.refreshLogs()
                }
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: Exception) {
                state.status = Status()
                if (state.message == null) state.message = "BlockAds backend disconnected. Reopen the app to reconnect."
            }
        }
    }
    LaunchedEffect(state.message) {
        state.message?.let { snackbar.showSnackbar(it); state.message = null }
    }

    if (state.loading) {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
            Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(14.dp)) {
                Icon(BlockAdsIcons.Shield, "BlockAds", tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(52.dp))
                Text("BlockAds", style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold)
                CircularProgressIndicator(Modifier.size(24.dp), strokeWidth = 2.dp)
                Text("Starting Windows protection engine", color = TextSecondary, style = MaterialTheme.typography.bodySmall)
            }
        }
        return
    }

    BoxWithConstraints(Modifier.fillMaxSize()) {
        val wide = maxWidth >= 760.dp && maxHeight >= 420.dp
        Scaffold(
            snackbarHost = { SnackbarHost(snackbar) },
            bottomBar = {
                if (!wide && state.detail == null) {
                    Box(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 10.dp), contentAlignment = Alignment.Center) {
                        DesktopCapsuleNav(state, vertical = false)
                    }
                }
            },
        ) { padding ->
            Row(Modifier.fillMaxSize().padding(padding)) {
                if (wide) {
                    Column(
                        Modifier.width(if (state.settings.showNavigationLabels) 92.dp else 72.dp).fillMaxHeight().padding(vertical = 18.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        Icon(BlockAdsIcons.Shield, "BlockAds", tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(30.dp))
                        if (state.settings.showNavigationLabels) Text("BlockAds", style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.Bold)
                        Spacer(Modifier.weight(1f))
                        DesktopCapsuleNav(state, vertical = true)
                        Spacer(Modifier.weight(1f))
                        Box(Modifier.size(7.dp).clip(CircleShape).background(if (state.status.running) MaterialTheme.colorScheme.primary else DangerRed))
                        if (state.settings.showNavigationLabels) Text(if (state.status.running) "Protected" else "Off", style = MaterialTheme.typography.labelSmall, color = TextSecondary)
                    }
                }
                Box(Modifier.weight(1f).fillMaxHeight()) {
                    val innerPadding = PaddingValues(0.dp)
                    when (state.detail) {
                        DetailPage.Logs -> LogsScreen(state, innerPadding, onBack = { state.detail = null })
                        DetailPage.Statistics -> StatisticsScreen(state, innerPadding, onBack = { state.detail = null })
                        DetailPage.Profiles -> ProfilesScreen(state, innerPadding, onBack = { state.detail = null })
                        DetailPage.Web -> WebScreen(state, innerPadding, onBack = { state.detail = null })
                        null -> when (state.currentTab) {
                            RootTab.Home -> HomeScreen(state, innerPadding, { state.detail = DetailPage.Logs }, { state.detail = DetailPage.Statistics }, { state.detail = DetailPage.Profiles }, { state.detail = DetailPage.Web })
                            RootTab.Filters -> FiltersScreen(state, innerPadding)
                            RootTab.DomainRules -> DomainRulesScreen(state, innerPadding)
                            RootTab.Applications -> ApplicationsScreen(state, innerPadding)
                            RootTab.Settings -> SettingsScreen(state, innerPadding, { state.currentTab = RootTab.Filters }, { state.detail = DetailPage.Web }, { state.currentTab = RootTab.Applications })
                        }
                    }
                }
            }
        }
    }
}

// Desktop adaptation of Android 7.2.2's FloatingCapsuleNavigationRail/BottomBar.
// Selection uses Material surface tokens and a spring indicator rather than
// Android-specific window insets and touch-glass shaders.
@Composable
private fun DesktopCapsuleNav(state: DesktopState, vertical: Boolean) {
    val labels = state.settings.showNavigationLabels
    val itemHeight = if (labels) 60.dp else 52.dp
    val selected = RootTab.entries.indexOf(state.currentTab)
    val color = MaterialTheme.colorScheme
    val shape = RoundedCornerShape(itemHeight / 2 + 4.dp)
    Surface(
        modifier = if (vertical) Modifier.width(if (labels) 76.dp else 58.dp) else Modifier.widthIn(max = 520.dp).fillMaxWidth(),
        shape = shape,
        color = color.surfaceContainerHigh,
        tonalElevation = 2.dp,
        shadowElevation = 4.dp,
        border = BorderStroke(1.dp, color.outlineVariant.copy(alpha = 0.42f)),
    ) {
        BoxWithConstraints(Modifier.padding(4.dp)) {
            val step = if (vertical) itemHeight else maxWidth / RootTab.entries.size
            val offset by animateDpAsState(step * selected, spring(dampingRatio = 0.8f, stiffness = Spring.StiffnessMediumLow), label = "navigation-indicator")
            val indicator = if (vertical) Modifier.offset(y = offset).height(itemHeight).fillMaxWidth() else Modifier.offset(x = offset).width(step).height(itemHeight)
            if (state.detail == null) Box(indicator.clip(CircleShape).background(color.primary.copy(alpha = 0.17f)).border(1.dp, color.primary.copy(alpha = 0.24f), CircleShape))
            if (vertical) Column(Modifier.fillMaxWidth().selectableGroup()) {
                RootTab.entries.forEach { tab -> CapsuleItem(tab, state, labels, Modifier.height(itemHeight).fillMaxWidth()) }
            } else Row(Modifier.fillMaxWidth().selectableGroup()) {
                RootTab.entries.forEach { tab -> CapsuleItem(tab, state, labels, Modifier.height(itemHeight).weight(1f)) }
            }
        }
    }
}

@Composable
private fun CapsuleItem(tab: RootTab, state: DesktopState, labels: Boolean, modifier: Modifier) {
    val selected = state.currentTab == tab && state.detail == null
    val tint by animateColorAsState(if (selected) MaterialTheme.colorScheme.primary else TextSecondary, label = "navigation-tint")
    Column(
        modifier.clip(CircleShape).selectable(selected, role = Role.Tab, onClick = { state.detail = null; state.currentTab = tab }),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Icon(tab.icon, tab.label, Modifier.size(23.dp), tint = tint)
        if (labels) {
            Spacer(Modifier.height(2.dp))
            Text(tab.label, color = tint, style = MaterialTheme.typography.labelSmall, fontWeight = if (selected) FontWeight.Bold else FontWeight.Medium, maxLines = 1)
        }
    }
}
