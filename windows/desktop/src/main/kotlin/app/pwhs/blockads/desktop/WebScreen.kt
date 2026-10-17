package app.pwhs.blockads.desktop

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun WebScreen(state: DesktopState, padding: PaddingValues, onBack: () -> Unit) {
    val scope = rememberCoroutineScope()
    var install by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) { state.loadCertificate() }
    Column(Modifier.fillMaxSize().padding(padding)) {
        TopAppBar(
            title = { Text("Web filtering", fontWeight = FontWeight.Bold) },
            navigationIcon = { IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, "Back") } },
            actions = { IconButton(onClick = { scope.launch { state.loadCertificate() } }) { Icon(Icons.Default.Refresh, "Refresh certificate") } },
        )
        Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(24.dp), verticalArrangement = Arrangement.spacedBy(16.dp)) {
            SectionHeader("Beyond DNS", "Block ad URLs and apply the original Android engine's cosmetic rules and scriptlets to web pages.")
            SectionCard {
                SettingsToggleItem(Icons.Default.Language, "Web filtering", "Use the local BlockAds HTTP proxy in apps that follow Windows proxy settings.", state.settings.webFilteringEnabled, enabled = !state.status.running && !state.busy) {
                    scope.launch { state.updateSettings { s -> s.copy(webFilteringEnabled = it, httpsFilteringEnabled = if (it) s.httpsFilteringEnabled else false) } }
                }
                DividerInset()
                SettingsToggleItem(Icons.Default.Https, "HTTPS filtering", "Decrypt supported sites locally using this PC's BlockAds certificate.", state.settings.httpsFilteringEnabled, enabled = !state.status.running && !state.busy && state.cert.trusted && state.settings.webFilteringEnabled) {
                    scope.launch { state.updateSettings { s -> s.copy(httpsFilteringEnabled = it) } }
                }
            }
            if (state.status.running) Text("Pause protection to change filtering modes or certificate trust.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            SectionHeader("Local certificate")
            SectionCard {
                Column(Modifier.padding(20.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Icon(if (state.cert.trusted) Icons.Default.VerifiedUser else Icons.Default.LockOpen, null, tint = MaterialTheme.colorScheme.primary)
                        Spacer(Modifier.width(12.dp))
                        Text(if (state.cert.trusted) "Trusted by Windows" else "HTTPS setup required", style = MaterialTheme.typography.titleMedium)
                    }
                    Text("Each PC has its own certificate. Its private key stays in your local BlockAds data folder. Banking, payment, and other sensitive sites use encrypted passthrough.", style = MaterialTheme.typography.bodyMedium)
                    if (state.cert.thumbprint.isNotBlank()) SelectionContainer { Text(state.cert.thumbprint, style = MaterialTheme.typography.labelSmall) }
                    Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                        Button(shape = RoundedCornerShape(8.dp), onClick = { install = true }, enabled = !state.status.running && !state.busy && !state.cert.trusted) { Text("Install certificate") }
                        OutlinedButton(shape = RoundedCornerShape(8.dp), onClick = { scope.launch {
                            state.updateSettings { it.copy(httpsFilteringEnabled = false) }
                            if (state.message == null) state.trustCertificate(false)
                        } }, enabled = !state.status.running && !state.busy && state.cert.trusted) { Text("Remove certificate") }
                    }
                }
            }
            SectionHeader("Coverage")
            SectionCard {
                Column(Modifier.padding(20.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Text("DNS filtering covers system resolver queries. Web filtering adds URL blocking, cosmetic CSS, and scriptlets for apps using the Windows proxy.")
                    Text("Apps with their own proxy, direct QUIC, or private DNS may bypass some filtering. Firefox may need Windows certificate trust enabled in its settings.")
                    Text("Local devices and sensitive or pinned services keep their original TLS connection. Site changes can affect ad-blocking results.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
            Spacer(Modifier.height(24.dp))
        }
    }
    if (install) AlertDialog(
        onDismissRequest = { install = false },
        title = { Text("Trust this PC's BlockAds certificate?") },
        text = { Text("This allows BlockAds to filter HTTPS pages locally in compatible apps. Windows will trust certificates signed by this local key. You can remove it from this screen after pausing protection.") },
        confirmButton = { Button(shape = RoundedCornerShape(8.dp), onClick = { install = false; scope.launch { state.trustCertificate(true) } }) { Text("Install locally") } },
        dismissButton = { TextButton(onClick = { install = false }) { Text("Cancel") } },
    )
}
