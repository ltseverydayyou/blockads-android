package app.pwhs.blockads.desktop

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.CloudDownload
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.FilterList
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Shield
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TextField
import androidx.compose.material3.TextFieldDefaults
import androidx.compose.material3.ScrollableTabRow
import androidx.compose.material3.Tab
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun FiltersScreen(state: DesktopState, padding: PaddingValues) {
    val scope = rememberCoroutineScope()
    var searchVisible by remember { mutableStateOf(false) }
    var search by remember { mutableStateOf("") }
    var showAdd by remember { mutableStateOf(false) }
    var selected by remember { mutableStateOf(DesktopFilterCategory.ALL) }

    LaunchedEffect(Unit) { state.refreshFilters() }

    Column(Modifier.fillMaxSize().padding(padding)) {
        TopAppBar(
            title = { Text("Filter setup", fontWeight = FontWeight.Bold) },
            actions = {
                IconButton(onClick = { searchVisible = !searchVisible; if (!searchVisible) search = "" }) {
                    Icon(if (searchVisible) Icons.Default.Close else Icons.Default.Search, "Search", tint = TextSecondary)
                }
                IconButton(onClick = { showAdd = true }, enabled = !state.busy) {
                    Icon(Icons.Default.Add, "Add filter list", tint = MaterialTheme.colorScheme.primary)
                }
                TextButton(onClick = { scope.launch { state.updateFilters() } }, enabled = !state.busy) {
                    if (state.busy) CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp)
                    else Icon(Icons.Default.CloudDownload, null, Modifier.size(18.dp))
                    Spacer(Modifier.width(8.dp))
                    Text(if (state.busy) "Updating" else "Update all")
                }
            },
            colors = TopAppBarDefaults.topAppBarColors(containerColor = MaterialTheme.colorScheme.background),
        )
        AnimatedVisibility(searchVisible, enter = fadeIn(), exit = fadeOut()) {
            TextField(
                value = search,
                onValueChange = { search = it },
                placeholder = { Text("Search filter lists", color = TextSecondary) },
                leadingIcon = { Icon(Icons.Default.Search, null, tint = TextSecondary) },
                trailingIcon = if (search.isNotEmpty()) {{ IconButton(onClick = { search = "" }) { Icon(Icons.Default.Close, "Clear") } }} else null,
                modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 4.dp),
                shape = RoundedCornerShape(16.dp),
                colors = TextFieldDefaults.colors(
                    focusedContainerColor = MaterialTheme.colorScheme.surfaceVariant,
                    unfocusedContainerColor = MaterialTheme.colorScheme.surfaceVariant,
                    focusedIndicatorColor = Color.Transparent,
                    unfocusedIndicatorColor = Color.Transparent,
                ),
                singleLine = true,
            )
        }

        val categories = DesktopFilterCategory.entries
        val matched = state.filters.filter { search.isBlank() || it.name.contains(search, true) || it.description.contains(search, true) || it.url.contains(search, true) }
        val visible = matched.filter { it.matchesDesktopCategory(selected) }
            .sortedWith(compareByDescending<FilterList> { it.enabled }.thenBy { it.name.lowercase() })
        ScrollableTabRow(
            selectedTabIndex = categories.indexOf(selected),
            edgePadding = 12.dp,
            containerColor = MaterialTheme.colorScheme.background,
            contentColor = MaterialTheme.colorScheme.primary,
        ) {
            categories.forEach { category ->
                val enabled = state.filters.count { it.enabled && it.matchesDesktopCategory(category) }
                Tab(selected == category, onClick = { selected = category }, text = {
                    Text(if (enabled > 0) "${category.title} ($enabled)" else category.title,
                        maxLines = 1, style = MaterialTheme.typography.labelLarge)
                })
            }
        }
        Row(Modifier.fillMaxWidth().padding(horizontal = 20.dp, vertical = 10.dp), verticalAlignment = Alignment.CenterVertically) {
            Text("${visible.size} filter lists", style = MaterialTheme.typography.labelMedium, color = TextSecondary, modifier = Modifier.weight(1f))
            Text("${state.filters.count { it.enabled }} enabled overall", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.primary)
        }

        if (visible.isEmpty()) {
            Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    Icon(Icons.Default.FilterList, null, Modifier.size(56.dp), tint = TextSecondary.copy(alpha = 0.6f))
                    Spacer(Modifier.height(12.dp))
                    Text(if (search.isNotBlank()) "No filters match your search" else "No filters in this category", color = TextSecondary)
                    if (selected == DesktopFilterCategory.CUSTOM) TextButton(onClick = { showAdd = true }) { Text("Add filter list") }
                }
            }
        } else {
            // Each filter is an independent lazy row. A hundred-filter catalog
            // must not compose every hidden switch and description at once.
            LazyColumn(
                Modifier.fillMaxSize().padding(horizontal = 16.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
                contentPadding = PaddingValues(bottom = 24.dp),
            ) {
                items(visible, key = { it.id }) { filter -> FilterCard(listOf(filter), state) }
            }
        }
    }

    if (showAdd) AddFilterDialog(
        busy = state.busy,
        onDismiss = { showAdd = false },
        onAdd = { name, url -> scope.launch { state.addFilter(name, url); if (state.message == null) showAdd = false } },
    )
}

@Composable
private fun FilterCard(filters: List<FilterList>, state: DesktopState) {
    val scope = rememberCoroutineScope()
    Card(
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
        shape = RoundedCornerShape(16.dp),
    ) {
        filters.forEachIndexed { index, filter ->
            Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 12.dp), verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text(
                        filter.name,
                        style = MaterialTheme.typography.titleSmall,
                        fontWeight = FontWeight.Medium,
                        color = if (filter.enabled) MaterialTheme.colorScheme.onBackground else TextSecondary,
                    )
                    if (filter.builtIn) {
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(3.dp)) {
                            Icon(Icons.Default.Shield, null, Modifier.size(10.dp), tint = MaterialTheme.colorScheme.primary)
                            Text("Built-in", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.primary, fontWeight = FontWeight.SemiBold)
                        }
                    }
                    if (filter.description.isNotBlank()) Text(filter.description, style = MaterialTheme.typography.bodySmall, color = TextSecondary, maxLines = 2, overflow = TextOverflow.Ellipsis)
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        if (filter.ruleCount > 0) Text("${formatCount(filter.ruleCount)} rules", style = MaterialTheme.typography.labelSmall, color = TextSecondary)
                        if (filter.lastUpdated > 0) Text(formatDate(filter.lastUpdated), style = MaterialTheme.typography.labelSmall, color = TextSecondary)
                    }
                    Text(filter.url, style = MaterialTheme.typography.labelSmall, color = TextSecondary.copy(alpha = 0.6f), maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
                if (!filter.builtIn) {
                    IconButton(onClick = { scope.launch { state.removeFilter(filter) } }, modifier = Modifier.size(32.dp)) {
                        Icon(Icons.Default.Delete, "Delete", tint = TextSecondary.copy(alpha = 0.6f), modifier = Modifier.size(16.dp))
                    }
                }
                Switch(
                    checked = filter.enabled,
                    enabled = !state.busy,
                    onCheckedChange = { scope.launch { state.setFilter(filter, it) } },
                    colors = SwitchDefaults.colors(checkedThumbColor = MaterialTheme.colorScheme.onPrimary, checkedTrackColor = MaterialTheme.colorScheme.primary),
                )
            }
            if (index != filters.lastIndex) HorizontalDivider(Modifier.padding(horizontal = 16.dp), color = MaterialTheme.colorScheme.outline.copy(alpha = 0.1f))
        }
    }
}

@Composable
private fun AddFilterDialog(busy: Boolean, onDismiss: () -> Unit, onAdd: (String, String) -> Unit) {
    var name by remember { mutableStateOf("") }
    var url by remember { mutableStateOf("") }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("Add filter list") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Text("BlockAds will compile the same filter format used by the Android app.", color = TextSecondary, style = MaterialTheme.typography.bodySmall)
                OutlinedTextField(name, { name = it }, label = { Text("Name") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(url, { url = it }, label = { Text("Filter URL") }, singleLine = true, modifier = Modifier.fillMaxWidth())
            }
        },
        confirmButton = { Button(onClick = { onAdd(name, url) }, enabled = name.isNotBlank() && url.isNotBlank() && !busy) { Text("Add") } },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Cancel") } },
    )
}
