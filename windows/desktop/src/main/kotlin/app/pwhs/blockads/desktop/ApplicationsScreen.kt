package app.pwhs.blockads.desktop

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import java.awt.FileDialog
import java.awt.Frame
import java.io.File

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ApplicationsScreen(state: DesktopState, padding: PaddingValues) {
    val scope = rememberCoroutineScope()
    var adding by remember { mutableStateOf(false) }
    var path by remember { mutableStateOf("") }
    LaunchedEffect(Unit) { state.refreshApps() }
    Column(Modifier.fillMaxSize().padding(padding)) {
        TopAppBar(
            title = { Text("Applications", fontWeight = FontWeight.Bold) },
            actions = { IconButton(onClick = { path = ""; adding = true }) { Icon(Icons.Default.Add, "Add application") } },
        )
        LazyColumn(Modifier.fillMaxSize().padding(horizontal = 24.dp), verticalArrangement = Arrangement.spacedBy(16.dp), contentPadding = PaddingValues(bottom = 32.dp)) {
            item {
                SectionHeader("Windows firewall", "Executable rules are enforced by Windows Defender Firewall while BlockAds protection is on.")
                SectionCard {
                    SettingsToggleItem(Icons.Default.Shield, "App firewall", "Block outbound internet access for selected programs on all network profiles.", state.settings.firewallEnabled, enabled = !state.busy) {
                        scope.launch { state.updateSettings { s -> s.copy(firewallEnabled = it) } }
                    }
                }
            }
            item {
                Text("Web bypass skips HTTP/HTTPS filtering for the selected executable. System DNS rules still apply. Select the program that opens network connections, rather than its launcher.", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            if (state.apps.isEmpty()) item {
                SectionCard { Column(Modifier.fillMaxWidth().padding(24.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    Icon(Icons.Default.Apps, null, tint = MaterialTheme.colorScheme.primary)
                    Text("No application rules", style = MaterialTheme.typography.titleMedium)
                    Text("Choose an .exe file to block its connections or bypass web filtering.")
                    OutlinedButton(shape = RoundedCornerShape(8.dp), onClick = { adding = true }) { Text("Choose application") }
                } }
            }
            items(state.apps, key = { it.id }) { app ->
                SectionCard { Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Icon(Icons.Default.DesktopWindows, null, tint = MaterialTheme.colorScheme.primary)
                        Spacer(Modifier.width(12.dp))
                        Column(Modifier.weight(1f)) {
                            Text(app.name, style = MaterialTheme.typography.titleMedium)
                            Text(app.path, style = MaterialTheme.typography.bodySmall, maxLines = 2, overflow = TextOverflow.Ellipsis)
                        }
                        IconButton(onClick = { scope.launch { state.deleteApp(app) } }, enabled = !state.busy) { Icon(Icons.Default.Delete, "Remove rule") }
                    }
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Column(Modifier.weight(1f)) {
                            Text("Block internet access")
                            Text(if (state.status.firewallActive) "Enforced by Windows firewall" else "Applies when protection and app firewall are on", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                        Switch(app.blocked, onCheckedChange = { scope.launch { state.saveApp(app.copy(blocked = it)) } }, enabled = !state.busy)
                    }
                    HorizontalDivider()
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text("Bypass web filtering", Modifier.weight(1f))
                        Switch(app.bypassWeb, onCheckedChange = { scope.launch { state.saveApp(app.copy(bypassWeb = it)) } }, enabled = !state.busy && !app.blocked)
                    }
                } }
            }
            item { OutlinedButton(shape = RoundedCornerShape(8.dp), onClick = { path = ""; adding = true }, modifier = Modifier.fillMaxWidth()) { Icon(Icons.Default.Add, null); Spacer(Modifier.width(8.dp)); Text("Add application") } }
        }
    }
    if (adding) AlertDialog(
        onDismissRequest = { adding = false },
        title = { Text("Add Windows application") },
        text = { Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
            OutlinedTextField(path, { path = it }, label = { Text("Executable path") }, modifier = Modifier.fillMaxWidth(), singleLine = true)
            OutlinedButton(shape = RoundedCornerShape(8.dp), onClick = {
                val dialog = FileDialog(null as Frame?, "Select application", FileDialog.LOAD)
                dialog.file = "*.exe"
                dialog.isVisible = true
                if (dialog.file != null) path = File(dialog.directory, dialog.file).absolutePath
                dialog.dispose()
            }) { Text("Browse .exe files") }
        } },
        confirmButton = { Button(shape = RoundedCornerShape(8.dp), onClick = { scope.launch { state.saveApp(AppRule(path = path)); if (state.message == null) adding = false } }, enabled = path.isNotBlank() && !state.busy) { Text("Add") } },
        dismissButton = { TextButton(onClick = { adding = false }) { Text("Cancel") } },
    )
}
