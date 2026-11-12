package app.pwhs.blockads.desktop

import java.awt.Color
import java.awt.Dimension
import java.awt.Font
import java.awt.Frame
import java.awt.Graphics
import java.awt.Graphics2D
import java.awt.GraphicsEnvironment
import java.awt.Point
import java.awt.RenderingHints
import java.awt.Toolkit
import java.awt.Window
import java.awt.event.ActionEvent
import java.awt.event.KeyEvent
import java.awt.event.WindowAdapter
import java.awt.event.WindowEvent
import java.awt.geom.RoundRectangle2D
import javax.swing.AbstractAction
import javax.swing.BorderFactory
import javax.swing.Box
import javax.swing.BoxLayout
import javax.swing.JButton
import javax.swing.JComponent
import javax.swing.JDialog
import javax.swing.JLabel
import javax.swing.JPanel
import javax.swing.JSeparator
import javax.swing.KeyStroke
import javax.swing.SwingConstants

internal class TrayMenu(
    anchor: Point,
    dark: Boolean,
    status: TrayStatus,
    private val onAction: (DesktopAction) -> Unit,
) : JDialog(null as Frame?, "BlockAds tray menu", false) {
    private val panelColor = Color(if (dark) 0x161B22 else 0xFFFFFF)
    private val borderColor = Color(if (dark) 0x30363D else 0xD0D7DE)
    private val textColor = Color(if (dark) 0xF0F6FC else 0x1F2328)
    private val mutedColor = Color(if (dark) 0xAAB4C0 else 0x57606A)
    private val accentColor = Color(if (dark) 0x56D364 else 0x1A7F37)
    private val hoverColor = Color(if (dark) 0x26303B else 0xE9EEF4)
    private val exitColor = Color(if (dark) 0xFF9A92 else 0xA40E26)
    private val menuFont = Font("Segoe UI", Font.PLAIN, 13)
    private val rows = mutableListOf<JButton>()
    private val statusLabel = JLabel()
    private val toggle = button(DesktopAction.ToggleProtection)

    init {
        isUndecorated = true
        type = Window.Type.POPUP
        isAlwaysOnTop = true
        defaultCloseOperation = DISPOSE_ON_CLOSE
        contentPane = JPanel().apply {
            layout = BoxLayout(this, BoxLayout.Y_AXIS)
            background = panelColor
            border = BorderFactory.createCompoundBorder(
                BorderFactory.createLineBorder(borderColor),
                BorderFactory.createEmptyBorder(7, 7, 7, 7),
            )
            add(JLabel("BlockAds").apply {
                font = menuFont.deriveFont(Font.BOLD, 15f)
                foreground = textColor
                border = BorderFactory.createEmptyBorder(3, 9, 2, 9)
            })
            add(statusLabel.apply {
                font = menuFont
                border = BorderFactory.createEmptyBorder(0, 9, 6, 9)
            })
            add(toggle)
            addDivider()
            listOf(DesktopAction.Open, DesktopAction.Filters, DesktopAction.Rules, DesktopAction.Apps,
                DesktopAction.Logs, DesktopAction.Web, DesktopAction.Settings).forEach { add(button(it)) }
            addDivider()
            add(button(DesktopAction.CheckForUpdates))
            add(button(DesktopAction.Exit, exitColor))
        }
        update(status)
        addWindowFocusListener(object : WindowAdapter() {
            override fun windowLostFocus(event: WindowEvent) = dispose()
        })
        bind(KeyEvent.VK_ESCAPE, "close") { dispose() }
        bind(KeyEvent.VK_UP, "previous") { moveFocus(-1) }
        bind(KeyEvent.VK_DOWN, "next") { moveFocus(1) }
        pack()
        location = menuLocation(anchor)
        runCatching { shape = RoundRectangle2D.Double(0.0, 0.0, width.toDouble(), height.toDouble(), 12.0, 12.0) }
    }

    fun update(status: TrayStatus) {
        statusLabel.text = status.label
        statusLabel.foreground = if (status.active) accentColor else mutedColor
        toggle.text = if (status.active) "Pause protection" else "Resume protection"
        toggle.isEnabled = status.canToggle
    }

    private fun button(action: DesktopAction, color: Color = textColor): JButton {
        val button = object : JButton(action.label) {
            override fun paintComponent(graphics: Graphics) {
                if (isEnabled && (model.isRollover || isFocusOwner)) {
                    val paint = graphics.create() as Graphics2D
                    paint.setRenderingHint(RenderingHints.KEY_ANTIALIASING, RenderingHints.VALUE_ANTIALIAS_ON)
                    paint.color = hoverColor
                    paint.fillRoundRect(0, 0, width, height, 8, 8)
                    paint.dispose()
                }
                super.paintComponent(graphics)
            }
        }
        button.apply {
            font = menuFont
            foreground = color
            horizontalAlignment = SwingConstants.LEFT
            border = BorderFactory.createEmptyBorder(0, 9, 0, 9)
            isContentAreaFilled = false
            isFocusPainted = false
            isRolloverEnabled = true
            alignmentX = JComponent.LEFT_ALIGNMENT
            preferredSize = Dimension(223, 30)
            maximumSize = Dimension(Int.MAX_VALUE, 30)
            addActionListener {
                dispose()
                onAction(action)
            }
        }
        rows.add(button)
        return button
    }

    private fun JPanel.addDivider() {
        add(Box.createVerticalStrut(4))
        add(JSeparator().apply {
            foreground = borderColor
            background = borderColor
            alignmentX = JComponent.LEFT_ALIGNMENT
            maximumSize = Dimension(Int.MAX_VALUE, 1)
        })
        add(Box.createVerticalStrut(4))
    }

    private fun bind(key: Int, name: String, action: () -> Unit) {
        rootPane.getInputMap(JComponent.WHEN_IN_FOCUSED_WINDOW).put(KeyStroke.getKeyStroke(key, 0), name)
        rootPane.actionMap.put(name, object : AbstractAction() {
            override fun actionPerformed(event: ActionEvent) = action()
        })
    }

    private fun moveFocus(step: Int) {
        val enabled = rows.filter { it.isEnabled }
        if (enabled.isEmpty()) return
        val focused = enabled.indexOfFirst { it.isFocusOwner }
        val next = if (focused < 0) {
            if (step > 0) 0 else enabled.lastIndex
        } else Math.floorMod(focused + step, enabled.size)
        enabled[next].requestFocusInWindow()
    }

    private fun menuLocation(anchor: Point): Point {
        val screens = GraphicsEnvironment.getLocalGraphicsEnvironment()
        val screen = screens.screenDevices.map { it.defaultConfiguration }.firstOrNull { it.bounds.contains(anchor) }
            ?: screens.defaultScreenDevice.defaultConfiguration
        val bounds = screen.bounds
        val insets = Toolkit.getDefaultToolkit().getScreenInsets(screen)
        val left = bounds.x + insets.left
        val top = bounds.y + insets.top
        val right = bounds.x + bounds.width - insets.right
        val bottom = bounds.y + bounds.height - insets.bottom
        val above = anchor.y - height - 8
        val y = if (above >= top) above else anchor.y + 8
        return Point(
            (anchor.x - width + 12).coerceIn(left, maxOf(left, right - width)),
            y.coerceIn(top, maxOf(top, bottom - height)),
        )
    }
}
