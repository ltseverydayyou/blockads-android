package app.pwhs.blockads.data.datastore.prefs

import androidx.datastore.core.DataStore
import androidx.datastore.core.okio.OkioStorage
import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.PreferencesSerializer
import org.junit.rules.TemporaryFolder
import java.io.File
import okio.FileSystem
import okio.Path.Companion.toPath

fun TemporaryFolder.newPreferencesDataStore(): DataStore<Preferences> {
    val file = File(newFolder(), "test.preferences_pb")
    return newFilePreferencesStore(file)
}

fun newFilePreferencesStore(file: File): DataStore<Preferences> = PreferenceDataStoreFactory.create(
    storage = OkioStorage(
        fileSystem = FileSystem.SYSTEM,
        serializer = PreferencesSerializer,
        producePath = { file.absolutePath.toPath() },
    ),
)
