package app.pwhs.blockads.desktop

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

class DesktopState {
    var apps by mutableStateOf<List<AppRule>>(emptyList())
    var cert by mutableStateOf(CertificateInfo())
    var dnsHistory by mutableStateOf<List<Float>>(emptyList())
    var blockHistory by mutableStateOf<List<Float>>(emptyList())
    var webHistory by mutableStateOf<List<Float>>(emptyList())
    private var lastStats: Status? = null
    var status by mutableStateOf(Status())
    var settings by mutableStateOf(Settings())
    var filters by mutableStateOf<List<FilterList>>(emptyList())
    var rules by mutableStateOf<List<Rule>>(emptyList())
    var profiles by mutableStateOf<List<Profile>>(emptyList())
    var logs by mutableStateOf<List<LogEntry>>(emptyList())
    var loading by mutableStateOf(true)
    var busy by mutableStateOf(false)
    var message by mutableStateOf<String?>(null)
    var availableUpdate by mutableStateOf<WindowsUpdate?>(null)

    private val settingsMutex = Mutex()

    suspend fun initialize() {
        loading = true
        BackendClient.persistedSettings()?.let { persisted ->
            settings = persisted
            runCatching { StartupManager.sync(persisted.startWithWindows) }
                .onFailure { message = it.message ?: it.toString() }
        }
        runCatching {
            BackendClient.ensureRunning()
            refreshAll()
            StartupManager.sync(settings.startWithWindows)
        }.onFailure { message = it.message ?: it.toString() }
        loading = false
    }

    suspend fun checkForUpdate() {
        availableUpdate = UpdateChecker.check()
    }

    suspend fun refreshAll() {
        status = BackendClient.status()
        settings = BackendClient.settings()
        filters = BackendClient.filters()
        rules = BackendClient.rules()
        profiles = BackendClient.profiles()
        logs = BackendClient.logs().sortedByDescending { it.timestamp }
        apps = BackendClient.apps()
    }

    suspend fun refreshStatus() {
        val next = BackendClient.status()
        val last = lastStats
        if (last != null && next.running && last.running) {
            dnsHistory = (dnsHistory + (next.stats.totalQueries - last.stats.totalQueries).coerceAtLeast(0).toFloat()).takeLast(20)
            blockHistory = (blockHistory + (next.stats.blockedQueries - last.stats.blockedQueries).coerceAtLeast(0).toFloat()).takeLast(20)
            webHistory = (webHistory + (next.web.received - last.web.received).coerceAtLeast(0).toFloat()).takeLast(20)
        } else {
            dnsHistory = emptyList(); blockHistory = emptyList(); webHistory = emptyList()
        }
        status = next
        lastStats = next
    }
    suspend fun refreshApps() = action { apps = BackendClient.apps() }
    suspend fun saveApp(rule: AppRule) = action { apps = BackendClient.saveApp(rule) }
    suspend fun deleteApp(rule: AppRule) = action { apps = BackendClient.deleteApp(rule) }
    suspend fun loadCertificate() = action { cert = BackendClient.certificate() }
    suspend fun trustCertificate(trust: Boolean) = action { cert = BackendClient.trustCertificate(trust) }

    suspend fun refreshFilters() { filters = BackendClient.filters() }
    suspend fun refreshRules() { rules = BackendClient.rules() }
    suspend fun refreshLogs() { logs = BackendClient.logs().sortedByDescending { it.timestamp } }

    suspend fun toggleProtection() = action {
        status = if (status.running) BackendClient.stopProtection() else BackendClient.startProtection()
        settings = BackendClient.settings()
    }

    suspend fun updateFilters() = action {
        BackendClient.updateFilters()
        filters = BackendClient.filters()
        status = BackendClient.status()
    }

    suspend fun setFilter(filter: FilterList, enabled: Boolean) = action {
        filters = BackendClient.setFilter(filter.id, enabled)
        settings = BackendClient.settings()
    }

    suspend fun addFilter(name: String, url: String) = action {
        BackendClient.addCustomFilter(name, url)
        filters = BackendClient.filters()
    }

    suspend fun removeFilter(filter: FilterList) = action {
        filters = BackendClient.removeCustomFilter(filter.id)
    }

    suspend fun activateProfile(profile: Profile) = action {
        BackendClient.activateProfile(profile.id)
        settings = BackendClient.settings()
        filters = BackendClient.filters()
    }

    suspend fun addRule(text: String) = action {
        BackendClient.addRule(text)
        rules = BackendClient.rules()
        status = BackendClient.status()
    }

    suspend fun setRule(rule: Rule, enabled: Boolean) = action {
        rules = BackendClient.setRule(rule.id, enabled)
    }

    suspend fun deleteRule(rule: Rule) = action {
        rules = BackendClient.deleteRule(rule.id)
        status = BackendClient.status()
    }

    suspend fun clearLogs() = action { logs = BackendClient.clearLogs() }

    suspend fun updateSettings(transform: (Settings) -> Settings) {
        settingsMutex.withLock {
            val previous = settings
            val next = transform(previous)
            if (next == previous) return

            settings = next
            busy = true
            message = null
            val startupChanged = next.startWithWindows != previous.startWithWindows
            var startupApplied = false
            try {
                if (startupChanged) {
                    StartupManager.sync(next.startWithWindows)
                    startupApplied = true
                }
                settings = BackendClient.saveSettings(next)
                status = BackendClient.status()
            } catch (t: Throwable) {
                if (startupApplied) {
                    runCatching { StartupManager.sync(previous.startWithWindows) }
                }
                settings = previous
                message = t.message ?: t.toString()
            } finally {
                busy = false
            }
        }
    }

    private suspend fun action(block: suspend () -> Unit) {
        busy = true
        message = null
        runCatching { block() }.onFailure { message = it.message ?: it.toString() }
        busy = false
    }
}
