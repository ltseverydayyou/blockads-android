package app.pwhs.blockads.desktop

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.ui.graphics.luminance
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color


@Composable
fun HomeAmbientBackground(
    vpnEnabled: Boolean,
    vpnConnecting: Boolean,
    vpnStopping: Boolean,
    modifier: Modifier = Modifier
) {
    val isDark = MaterialTheme.colorScheme.background.luminance() < 0.5f
    val primaryAccent = MaterialTheme.colorScheme.primary

    val (targetTint, targetSecondaryTint) = when {
        vpnStopping -> Pair(AccentOrange, DangerRed)
        vpnConnecting -> Pair(AccentBlue, Color(0xFF38BDF8))
        vpnEnabled -> Pair(primaryAccent, AccentTeal)
        else -> Pair(Color(0xFF8B5CF6), Color(0xFFEC4899))
    }

    val colorTransitionSpec = tween<Color>(durationMillis = 800)
    val tint by animateColorAsState(targetValue = targetTint, animationSpec = colorTransitionSpec, label = "tint")
    val secondaryTint by animateColorAsState(targetValue = targetSecondaryTint, animationSpec = colorTransitionSpec, label = "secondaryTint")

    val infiniteTransition = rememberInfiniteTransition(label = "background")
    val waveOffset by infiniteTransition.animateFloat(
        initialValue = 0f,
        targetValue = 100f,
        animationSpec = infiniteRepeatable(
            animation = tween(4000, easing = LinearEasing),
            repeatMode = RepeatMode.Reverse
        ),
        label = "wave"
    )

    val primaryAlpha = if (isDark) 0.20f else 0.15f
    val secondaryAlpha = if (isDark) 0.15f else 0.10f

    Canvas(modifier = modifier) {
        val first = Offset(size.width * 0.8f + waveOffset * 0.2f, size.height * 0.1f + waveOffset * 0.3f)
        val second = Offset(size.width * 0.2f - waveOffset * 0.4f, size.height * 0.8f - waveOffset * 0.2f)
        val firstRadius = size.minDimension * 0.95f + waveOffset * 0.5f
        val secondRadius = size.minDimension * 0.85f - waveOffset * 0.3f
        drawCircle(
            brush = Brush.radialGradient(listOf(tint.copy(alpha = primaryAlpha), Color.Transparent), center = first, radius = firstRadius),
            radius = firstRadius,
            center = first,
        )
        drawCircle(
            brush = Brush.radialGradient(listOf(secondaryTint.copy(alpha = secondaryAlpha), Color.Transparent), center = second, radius = secondRadius),
            radius = secondRadius,
            center = second,
        )
    }
}
