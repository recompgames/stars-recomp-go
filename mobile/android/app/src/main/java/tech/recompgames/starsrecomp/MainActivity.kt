package tech.recompgames.starsrecomp

import android.app.Activity
import android.app.AlertDialog
import android.app.UiModeManager
import android.content.ActivityNotFoundException
import android.content.ClipData
import android.content.Intent
import android.content.res.Configuration
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.provider.OpenableColumns
import android.view.KeyEvent
import android.view.WindowInsets
import android.widget.FrameLayout
import android.widget.Toast
import androidx.core.content.FileProvider
import java.io.File
import java.io.IOException
import kotlin.system.exitProcess
import tech.recompgames.starsrecomp.mobile.Mobile
import tech.recompgames.starsrecomp.mobile.Shell

class MainActivity : Activity(), Shell {
    private lateinit var view: GameView
    private var television = false

    override fun onCreate(state: Bundle?) {
        super.onCreate(state)
        val first = net == null
        if (first) {
            Mobile.setDataDir(filesDir.absolutePath)
            net = NetWorklet(applicationContext.assets).also(Mobile::setNetSink)
        }
        Mobile.setShell(this)
        television = getSystemService(UiModeManager::class.java).currentModeType == Configuration.UI_MODE_TYPE_TELEVISION
        Mobile.setDevice(!television)

        view = GameView(this) {
            finishAndRemoveTask()
            exitProcess(0) // the game can be started only once in a process
        }
        setContentView(FrameLayout(this).apply {
            addView(view)
            setOnApplyWindowInsetsListener { box, insets ->
                keepClear(box as FrameLayout, insets)
                insets
            }
        })
        if (first) Mobile.start()
        if (state == null) receive(intent)
    }

    override fun onStart() {
        super.onStart()
        net?.foreground()
    }

    override fun onResume() {
        super.onResume()
        view.resumeGame()
        takePushed()
    }

    override fun onPause() {
        val wrong = Mobile.background() // before the view stops
        if (wrong.isNotEmpty()) say(wrong)
        view.suspendGame()
        super.onPause()
    }

    override fun onStop() {
        net?.background()
        super.onStop()
    }

    override fun onDestroy() {
        if (isFinishing) net?.stopWorklet()
        super.onDestroy()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        receive(intent)
    }

    /** The bars of the system and the keyboard do not lie over the game. */
    private fun keepClear(box: FrameLayout, insets: WindowInsets) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            val types = WindowInsets.Type.systemBars() or WindowInsets.Type.displayCutout() or WindowInsets.Type.ime()
            val room = insets.getInsets(types)
            box.setPadding(room.left, room.top, room.right, room.bottom)
        } else {
            @Suppress("DEPRECATION")
            box.setPadding(insets.systemWindowInsetLeft, insets.systemWindowInsetTop, insets.systemWindowInsetRight, insets.systemWindowInsetBottom)
        }
    }

    /** Ebitengine does not report these keys. */
    override fun dispatchKeyEvent(event: KeyEvent): Boolean {
        val down = event.action == KeyEvent.ACTION_DOWN
        when (event.keyCode) {
            KeyEvent.KEYCODE_BACK -> if (!down && !event.isCanceled) Mobile.back()
            KeyEvent.KEYCODE_DPAD_CENTER, KeyEvent.KEYCODE_BUTTON_A -> Mobile.select(down)
            else -> return super.dispatchKeyEvent(event)
        }
        return true
    }

    // ---- what the game asks for, on a thread of its own

    override fun showKeyboard(show: Boolean) = runOnUiThread { view.showKeyboard(show) }

    override fun pickFile(program: Boolean) = runOnUiThread {
        val ask = Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("*/*")
        try {
            @Suppress("DEPRECATION")
            startActivityForResult(ask, if (program) PROGRAM else GAME_FILE)
        } catch (e: ActivityNotFoundException) {
            withoutPicker()
        }
    }

    /** The files may be in the folder already: then they are taken, and there is nothing to tell. */
    private fun withoutPicker() {
        if (!takePushed()) say(getString(R.string.no_picker, getExternalFilesDir(null)?.absolutePath))
    }

    override fun shareFile(name: String) = runOnUiThread {
        val data = Mobile.exportFile(name)
        if (data == null) {
            say(getString(R.string.cannot_read, name))
            return@runOnUiThread
        }
        val folder = File(cacheDir, "shared").apply { deleteRecursively(); mkdirs() }
        val file = File(folder, File(name).name).apply { writeBytes(data) }
        val uri = FileProvider.getUriForFile(this, "$packageName.files", file)
        val send = Intent(Intent.ACTION_SEND).setType("application/octet-stream").putExtra(Intent.EXTRA_STREAM, uri)
            .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        send.clipData = ClipData.newRawUri(file.name, uri) // this is what the permission is for
        try {
            startActivity(Intent.createChooser(send, file.name))
        } catch (e: ActivityNotFoundException) {
            say(getString(R.string.no_share))
        }
    }

    // ---- files for the game

    @Deprecated("Deprecated in Java")
    override fun onActivityResult(request: Int, result: Int, data: Intent?) {
        if (result == RESULT_OK) data?.data?.let { take(it, request == PROGRAM) }
        else if (television) withoutPicker() // it has only a stand-in that shows nothing
    }

    private fun receive(intent: Intent) {
        val uri = when (intent.action) {
            Intent.ACTION_VIEW -> intent.data
            Intent.ACTION_SEND -> @Suppress("DEPRECATION") intent.getParcelableExtra<Uri>(Intent.EXTRA_STREAM)
            else -> null
        }
        // another app must not make this one read its own private files
        if (uri?.scheme == "content") take(uri, false)
    }

    private fun take(uri: Uri, program: Boolean) {
        val wrong = try {
            val data = contentResolver.openInputStream(uri)?.use(::readSome) ?: throw IOException()
            if (program) Mobile.importProgram(data) else Mobile.importGameFile(nameOf(uri), data)
        } catch (e: IOException) {
            getString(R.string.cannot_read, nameOf(uri))
        } catch (e: RuntimeException) { // no permission, or whatever else the other app answers
            getString(R.string.cannot_read, nameOf(uri))
        }
        if (wrong.isNotEmpty()) say(wrong)
    }

    private fun readSome(from: java.io.InputStream): ByteArray {
        val data = java.io.ByteArrayOutputStream()
        val part = ByteArray(1 shl 16)
        while (true) {
            val n = from.read(part)
            if (n < 0) return data.toByteArray()
            data.write(part, 0, n)
            if (data.size() > MOST) throw IOException("too large") // no file of the game is
        }
    }

    /** The name that the other app gives, or the end of the address when it gives none or refuses. */
    private fun nameOf(uri: Uri): String {
        try {
            contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use {
                if (it.moveToFirst() && !it.isNull(0)) return it.getString(0)
            }
        } catch (e: RuntimeException) {
            // it is only a name
        }
        return uri.lastPathSegment ?: ""
    }

    /** Files that were copied into the app's outer folder over a cable, for a television without a file picker. */
    private fun takePushed(): Boolean {
        val files = getExternalFilesDir(null)?.listFiles { f -> f.isFile && f.length() <= MOST } ?: return false
        for (file in files.sortedBy { !it.name.endsWith(".exe", true) }) { // the program first
            val wrong = try {
                val data = file.readBytes()
                if (file.name.endsWith(".exe", true)) Mobile.importProgram(data) else Mobile.importGameFile(file.name, data)
            } catch (e: IOException) {
                getString(R.string.cannot_read, file.name)
            }
            if (wrong.isNotEmpty()) say(wrong)
            file.delete()
        }
        return files.isNotEmpty()
    }

    /** Android cuts a toast after two lines: a longer text stays in a window until the player has read it. */
    private fun say(text: String) {
        if (text.length <= SHORT || isFinishing) Toast.makeText(this, text, Toast.LENGTH_LONG).show()
        else AlertDialog.Builder(this).setMessage(text).setPositiveButton(android.R.string.ok, null).show()
    }

    private companion object {
        const val PROGRAM = 1
        const val GAME_FILE = 2
        const val MOST = 16 shl 20
        const val SHORT = 60 // letters that surely have room in two lines

        var net: NetWorklet? = null // for the whole process, as the game is
    }
}
