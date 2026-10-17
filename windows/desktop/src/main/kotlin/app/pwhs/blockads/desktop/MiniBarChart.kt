package app.pwhs.blockads.desktop

import androidx.compose.foundation.Canvas
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp


@Composable
fun MiniBarChart(
    data: List<Float>,
    color: Color,
    modifier: Modifier = Modifier,
    barWidth: Dp = 3.5.dp,
    barSpacing: Dp = 2.dp,
    barAlpha: Float = 0.35f
) {
    if (data.isEmpty()) return

    Canvas(modifier = modifier) {
        val count = data.size
        val widthPx = barWidth.toPx()
        val spacingPx = barSpacing.toPx()
        val totalWidth = count * widthPx + (count - 1) * spacingPx
        val startX = (size.width - totalWidth).coerceAtLeast(0f)
        val cornerRadius = CornerRadius(widthPx / 2f, widthPx / 2f)

        data.forEachIndexed { index, fraction ->
            val max = data.maxOrNull()?.coerceAtLeast(1f) ?: 1f
            val barHeight = (size.height * (fraction / max).coerceIn(0f, 1f))
            val left = startX + index * (widthPx + spacingPx)
            val top = size.height - barHeight
            drawRoundRect(
                color = color.copy(alpha = barAlpha),
                topLeft = Offset(left, top),
                size = Size(widthPx, barHeight),
                cornerRadius = cornerRadius
            )
        }
    }
}
