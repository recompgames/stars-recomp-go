package tech.recompgames.starsrecomp

import android.content.Context
import android.text.InputType
import android.view.KeyEvent
import android.view.inputmethod.BaseInputConnection
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputConnection
import android.view.inputmethod.InputMethodManager
import tech.recompgames.starsrecomp.mobile.EbitenView
import tech.recompgames.starsrecomp.mobile.Mobile

/** The game, and what is typed on the keyboard of the screen for it. */
class GameView(context: Context, private val ended: () -> Unit) : EbitenView(context) {
    private var typing = false

    fun showKeyboard(show: Boolean) {
        val keyboard = context.getSystemService(InputMethodManager::class.java)
        if (!show && !typing) return
        typing = show
        if (show) {
            requestFocus()
            keyboard.restartInput(this)
            keyboard.showSoftInput(this, 0)
        } else {
            keyboard.hideSoftInputFromWindow(windowToken, 0)
            keyboard.restartInput(this)
        }
    }

    override fun onCheckIsTextEditor() = typing

    override fun onCreateInputConnection(info: EditorInfo): InputConnection? {
        if (!typing) return null
        // no suggestions, so that every letter comes at once
        info.inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS or
            InputType.TYPE_TEXT_VARIATION_VISIBLE_PASSWORD
        info.imeOptions = EditorInfo.IME_ACTION_DONE or EditorInfo.IME_FLAG_NO_EXTRACT_UI or EditorInfo.IME_FLAG_NO_FULLSCREEN
        return Typed()
    }

    private inner class Typed : BaseInputConnection(this, false) {
        private var composing = "" // letters that the keyboard may still change

        private fun replace(text: String) {
            val same = composing.commonPrefixWith(text)
            repeat(composing.codePointCount(same.length, composing.length)) { Mobile.typeDelete() }
            if (text.length > same.length) Mobile.typeText(text.substring(same.length))
        }

        override fun setComposingText(text: CharSequence, cursor: Int): Boolean {
            replace(text.toString())
            composing = text.toString()
            return true
        }

        override fun commitText(text: CharSequence, cursor: Int): Boolean {
            if (text.toString() == "\n") return performEditorAction(EditorInfo.IME_ACTION_DONE)
            replace(text.toString())
            composing = ""
            return true
        }

        override fun finishComposingText(): Boolean {
            composing = ""
            return true
        }

        override fun deleteSurroundingText(before: Int, after: Int): Boolean {
            repeat(before) { Mobile.typeDelete() }
            return true
        }

        override fun performEditorAction(action: Int): Boolean {
            Mobile.typeEnter()
            return true
        }

        override fun sendKeyEvent(event: KeyEvent): Boolean {
            if (event.action == KeyEvent.ACTION_DOWN) {
                when (event.keyCode) {
                    KeyEvent.KEYCODE_DEL -> Mobile.typeDelete()
                    KeyEvent.KEYCODE_ENTER -> Mobile.typeEnter()
                    else -> if (event.unicodeChar != 0) Mobile.typeText(String(Character.toChars(event.unicodeChar)))
                }
            }
            return true
        }
    }

    /** The game ends only when the player leaves it. */
    override fun onErrorOnGameUpdate(e: Exception) {
        super.onErrorOnGameUpdate(e)
        ended()
    }
}
