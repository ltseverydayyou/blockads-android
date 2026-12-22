package app.pwhs.blockads.desktop

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import java.awt.Desktop
import java.net.URI

private fun browse(url: String) = runCatching { if (Desktop.isDesktopSupported()) Desktop.getDesktop().browse(URI(url)) }

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun HomeScreen(state: DesktopState, padding: PaddingValues, onLogs: () -> Unit, onStatistics: () -> Unit, onProfiles: () -> Unit, onWeb: () -> Unit) {
    val scope = rememberCoroutineScope()
    val running = state.status.running
    val connecting = state.busy || state.status.starting
    val hero: @Composable () -> Unit = {
        WindowsUpdateBanner(state)
        val activeProfile = state.profiles.firstOrNull { it.id == state.settings.activeProfile }
        Text(
            if (state.status.starting) "Starting protection" else if (running) "Protected" else if (state.status.pausedTrusted) "Paused" else "Unprotected",
            style = MaterialTheme.typography.headlineMedium,
            color = when { connecting -> AccentBlue; running -> MaterialTheme.colorScheme.primary; state.status.pausedTrusted -> SecurityOrange; else -> DangerRed },
            fontWeight = FontWeight.Bold,
            textAlign = TextAlign.Center,
        )
        Text(
            if (state.status.error.isNotBlank()) state.status.error else if (running) "Ads, trackers, and malicious domains are being filtered." else "Turn on protection to block ads and trackers system-wide.",
            style = MaterialTheme.typography.bodyMedium, color = TextSecondary, textAlign = TextAlign.Center,
            modifier = Modifier.padding(top = 8.dp, bottom = 12.dp).widthIn(max = 360.dp),
        )
        Surface(onClick = onWeb, shape = RoundedCornerShape(12.dp), color = MaterialTheme.colorScheme.primaryContainer) {
            Row(Modifier.padding(horizontal = 12.dp, vertical = 7.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(if (state.status.httpsActive) "DNS + HTTPS filtering" else if (state.settings.webFilteringEnabled) "DNS + Web filtering" else "Local DNS filtering", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onPrimaryContainer, fontWeight = FontWeight.SemiBold)
                Icon(Icons.Default.KeyboardArrowDown, null, Modifier.size(14.dp), tint = MaterialTheme.colorScheme.onPrimaryContainer)
            }
        }
        // Like Android's floating feature chips, show the currently active
        // Windows protection features around the main power control.
        Box(Modifier.fillMaxWidth().height(205.dp), contentAlignment = Alignment.Center) {
            PowerButton(running, connecting, { scope.launch { state.toggleProtection() } })
        }
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally)) {
            if (running) FeatureChip(Icons.Default.Dns, state.settings.dnsProtocol, { state.currentTab = RootTab.Settings })
            if (state.status.httpsActive || state.status.webActive) FeatureChip(Icons.Default.GppGood, if (state.status.httpsActive) "HTTPS" else "Web", onWeb)
            if (state.status.firewallActive) FeatureChip(Icons.Default.Shield, "Firewall", { state.currentTab = RootTab.Applications })
        }
        Spacer(Modifier.height(16.dp))
        OutlinedButton(onClick = onProfiles, shape = RoundedCornerShape(12.dp)) {
            Icon(BlockAdsIcons.Shield, null, Modifier.size(18.dp))
            Spacer(Modifier.width(8.dp))
            Text(activeProfile?.name ?: "Default profile")
            Spacer(Modifier.width(6.dp))
            Icon(Icons.Default.KeyboardArrowDown, null, Modifier.size(16.dp))
        }
        Spacer(Modifier.height(24.dp))
        HomeQuickActions(state, { browse("https://adblock.turtlecute.org/") }, onLogs, onWeb, { scope.launch { state.toggleProtection() } })
    }
    val stats: @Composable () -> Unit = {
        val total = state.status.stats.totalQueries
        val blocked = state.status.stats.blockedQueries
        val web = state.status.web
        val rate = if (total > 0) blocked.toDouble() / total else 0.0
        val enabledRules = state.filters.filter { it.enabled }.sumOf { it.ruleCount.toLong() }
        SectionHeader("Activity", "Live statistics for this protection session")
        Row(Modifier.fillMaxWidth().height(IntrinsicSize.Min), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            StatCard(Icons.Default.QueryStats, "DNS queries", formatCount(total), MaterialTheme.colorScheme.secondary, Modifier.weight(1f).fillMaxHeight(), state.dnsHistory)
            StatCard(Icons.Default.Block, "Blocked queries", formatCount(blocked), DangerRed, Modifier.weight(1f).fillMaxHeight(), state.blockHistory)
        }
        Spacer(Modifier.height(12.dp))
        SectionCard {
            Column(Modifier.fillMaxWidth().padding(16.dp)) {
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Icon(Icons.Default.Shield, null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(22.dp))
                    Spacer(Modifier.width(10.dp))
                    Text("Block rate", Modifier.weight(1f), color = TextSecondary, style = MaterialTheme.typography.labelMedium)
                    Text(String.format("%.1f%%", rate * 100), style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold)
                }
                Spacer(Modifier.height(12.dp))
                LinearProgressIndicator(progress = { rate.toFloat().coerceIn(0f, 1f) }, modifier = Modifier.fillMaxWidth().height(8.dp).clip(RoundedCornerShape(8.dp)), trackColor = MaterialTheme.colorScheme.surfaceContainerHighest)
                Spacer(Modifier.height(12.dp))
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                    Text("Filter rules", style = MaterialTheme.typography.bodySmall, color = TextSecondary)
                    Text(formatCount(enabledRules), style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.primary, fontWeight = FontWeight.Bold)
                }
            }
        }
        Spacer(Modifier.height(12.dp))
        Row(Modifier.fillMaxWidth().height(IntrinsicSize.Min), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            StatCard(Icons.Default.GppGood, "Web requests blocked", formatCount(web.blocked), SecurityOrange, Modifier.weight(1f).fillMaxHeight())
            StatCard(Icons.Default.DataSaverOn, "Web traffic received", formatBytes(web.received), MaterialTheme.colorScheme.primary, Modifier.weight(1f).fillMaxHeight(), state.webHistory)
        }
        Spacer(Modifier.height(12.dp))
        SectionCard {
            SettingItem(Icons.Default.Dns, "Active DNS", "${dnsProviderLabelForHome(state.settings.dnsProviderId)}  |  ${state.settings.dnsProtocol}", onClick = { state.currentTab = RootTab.Settings })
            DividerInset()
            SettingItem(Icons.Default.GppGood, "Web & HTTPS filtering", if (state.status.httpsActive) "HTTPS protection active" else if (state.status.webActive) "HTTP filtering active" else "Configure page-level blocking", onClick = onWeb)
        }
        Spacer(Modifier.height(16.dp))
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.weight(1f)) { SectionHeader("Recently blocked") }
            TextButton(onClick = onLogs) { Text("View logs") }
        }
        val recent = state.logs.filter { it.blocked }.take(5)
        SectionCard {
            if (recent.isEmpty()) {
                Text("Blocked requests will appear here as you use your PC.", Modifier.padding(16.dp), color = TextSecondary, style = MaterialTheme.typography.bodyMedium)
            } else recent.forEachIndexed { index, log ->
                Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 12.dp), verticalAlignment = Alignment.CenterVertically) {
                    Icon(Icons.Default.Block, null, tint = DangerRed, modifier = Modifier.size(20.dp))
                    Spacer(Modifier.width(12.dp))
                    Column(Modifier.weight(1f)) {
                        Text(log.domain, style = MaterialTheme.typography.titleSmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        Text(log.blockedBy.ifBlank { "BlockAds filter" }, style = MaterialTheme.typography.bodySmall, color = TextSecondary, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    }
                    Text("${log.responseTimeMs} ms", style = MaterialTheme.typography.labelSmall, color = TextSecondary)
                }
                if (index != recent.lastIndex) DividerInset()
            }
        }
        TextButton(onClick = onStatistics, modifier = Modifier.fillMaxWidth().padding(top = 8.dp)) { Text("Open activity statistics") }
    }

    Box(Modifier.fillMaxSize().padding(padding).background(MaterialTheme.colorScheme.background)) {
        if (state.settings.themeMode != "oled") HomeAmbientBackground(running, connecting, false, Modifier.fillMaxSize())
        Column(Modifier.fillMaxSize()) {
            TopAppBar(
                title = { Text("Home", fontWeight = FontWeight.Bold) },
                actions = {
                    IconButton(onClick = { browse("https://adblock.turtlecute.org/") }) { Icon(BlockAdsIcons.Bug, "Test blocking", tint = MaterialTheme.colorScheme.primary) }
                    IconButton(onClick = { browse("https://t.me/blockads_android") }) { Icon(BlockAdsIcons.Telegram, "Telegram", tint = MaterialTheme.colorScheme.primary) }
                    IconButton(onClick = onStatistics) { Icon(BlockAdsIcons.Chart, "Statistics", tint = MaterialTheme.colorScheme.primary) }
                    IconButton(onClick = onLogs) { Icon(BlockAdsIcons.History, "Logs", tint = MaterialTheme.colorScheme.primary) }
                },
                colors = TopAppBarDefaults.topAppBarColors(containerColor = Color.Transparent),
            )
            BoxWithConstraints(Modifier.fillMaxSize()) {
                if (maxWidth >= 740.dp) {
                    Row(Modifier.fillMaxSize().padding(horizontal = 22.dp), horizontalArrangement = Arrangement.spacedBy(22.dp)) {
                        Column(Modifier.weight(0.44f).fillMaxHeight().verticalScroll(rememberScrollState()).padding(top = 18.dp, bottom = 24.dp), horizontalAlignment = Alignment.CenterHorizontally) { hero() }
                        Column(Modifier.weight(0.56f).fillMaxHeight().verticalScroll(rememberScrollState()).padding(top = 6.dp, bottom = 24.dp)) { stats() }
                    }
                } else {
                    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = 18.dp, vertical = 12.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                        hero()
                        Spacer(Modifier.height(20.dp))
                        stats()
                        Spacer(Modifier.height(24.dp))
                    }
                }
            }
        }
    }
}

private fun dnsProviderLabelForHome(id: String): String = when (id) {
    "system" -> "System default"
    "adguard" -> "AdGuard DNS"
    "cloudflare" -> "Cloudflare DNS"
    "cloudflare_family" -> "Cloudflare Family"
    "google" -> "Google DNS"
    "mullvad" -> "Mullvad DNS"
    "opendns" -> "OpenDNS"
    "opendns_family" -> "OpenDNS Family Shield"
    "quad9" -> "Quad9"
    else -> id
}

@Composable
private fun FeatureChip(icon: ImageVector, label: String, onClick: () -> Unit) {
    Surface(onClick = onClick, color = MaterialTheme.colorScheme.surfaceContainerHigh, shape = RoundedCornerShape(18.dp)) {
        Row(Modifier.padding(horizontal = 9.dp, vertical = 7.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            Icon(icon, null, Modifier.size(14.dp), tint = MaterialTheme.colorScheme.primary)
            Text(label, style = MaterialTheme.typography.labelSmall, maxLines = 1)
        }
    }
}

@Composable
private fun HomeQuickActions(state: DesktopState, test: () -> Unit, logs: () -> Unit, web: () -> Unit, toggle: () -> Unit) {
    SectionCard {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Icon(Icons.Default.Bolt, null, Modifier.size(18.dp), tint = MaterialTheme.colorScheme.primary)
                Spacer(Modifier.width(6.dp))
                Text("Quick actions", style = MaterialTheme.typography.labelMedium, color = TextSecondary, fontWeight = FontWeight.SemiBold)
            }
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                QuickTile(Icons.Default.Shield, "Test blocking", MaterialTheme.colorScheme.primary, Modifier.weight(1f), test)
                QuickTile(BlockAdsIcons.History, "DNS logs", AccentBlue, Modifier.weight(1f), logs)
            }
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                QuickTile(Icons.Default.GppGood, "Web filter", SecurityOrange, Modifier.weight(1f), web)
                QuickTile(if (state.status.running) Icons.Default.PauseCircle else Icons.Default.PlayArrow, if (state.status.running) "Stop" else "Start", if (state.status.running) DangerRed else MaterialTheme.colorScheme.primary, Modifier.weight(1f), toggle, !state.busy && !state.status.starting)
            }
        }
    }
}

@Composable
private fun QuickTile(icon: ImageVector, label: String, accent: Color, modifier: Modifier, onClick: () -> Unit, enabled: Boolean = true) {
    Surface(onClick = onClick, modifier = modifier, enabled = enabled, shape = RoundedCornerShape(12.dp), color = MaterialTheme.colorScheme.surfaceContainerHigh) {
        Row(Modifier.padding(10.dp), verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.size(28.dp).clip(RoundedCornerShape(9.dp)).background(accent.copy(alpha = 0.14f)), contentAlignment = Alignment.Center) {
                Icon(icon, null, Modifier.size(17.dp), tint = accent)
            }
            Spacer(Modifier.width(8.dp))
            Text(label, style = MaterialTheme.typography.labelMedium, maxLines = 2, overflow = TextOverflow.Ellipsis)
        }
    }
}

// This is the Windows counterpart of HomeUpdateBanner in Android 7.2.2.
// It intentionally opens the official release in the browser rather than
// downloading or executing the Windows installer automatically.
@Composable
fun WindowsUpdateBanner(state: DesktopState) {
    val update = state.availableUpdate
    AnimatedVisibility(update != null, enter = fadeIn() + expandVertically(), exit = fadeOut() + shrinkVertically()) {
        update?.let {
            Card(Modifier.fillMaxWidth().padding(bottom = 16.dp), shape = RoundedCornerShape(16.dp), colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.primaryContainer)) {
                Column(Modifier.padding(16.dp)) {
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                        val onContainer = MaterialTheme.colorScheme.onPrimaryContainer
                        Icon(Icons.Default.SystemUpdate, null, Modifier.size(22.dp), tint = onContainer)
                        Spacer(Modifier.width(10.dp))
                        Text("Update available: v${it.version}", Modifier.weight(1f), style = MaterialTheme.typography.titleSmall, color = onContainer, fontWeight = FontWeight.SemiBold)
                        IconButton({ state.availableUpdate = null }, modifier = Modifier.size(32.dp)) { Icon(Icons.Default.Close, "Dismiss update banner", tint = onContainer) }
                    }
                    Text(it.changelog.ifBlank { "A newer Windows release is available." }, Modifier.padding(top = 8.dp), color = MaterialTheme.colorScheme.onPrimaryContainer.copy(alpha = .9f), style = MaterialTheme.typography.bodySmall, maxLines = 4, overflow = TextOverflow.Ellipsis)
                    Row(Modifier.fillMaxWidth().padding(top = 10.dp), horizontalArrangement = Arrangement.End) {
                        Button(onClick = { if (!UpdateChecker.open(it)) state.message = "Could not open the release in your browser." }, shape = RoundedCornerShape(10.dp)) { Text("View release") }
                    }
                }
            }
        }
    }
}

fun formatBytes(value: Long): String = when {
    value >= 1024 * 1024 * 1024 -> String.format("%.1f GB", value / (1024.0 * 1024 * 1024))
    value >= 1024 * 1024 -> String.format("%.1f MB", value / (1024.0 * 1024))
    value >= 1024 -> String.format("%.1f KB", value / 1024.0)
    else -> "$value B"
}
