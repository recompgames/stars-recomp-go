package tech.recompgames.starsrecomp

import android.content.res.AssetManager
import android.os.Handler
import android.os.HandlerThread
import android.util.Log
import java.nio.ByteBuffer
import java.util.concurrent.FutureTask
import tech.recompgames.starsrecomp.mobile.Mobile
import tech.recompgames.starsrecomp.mobile.NetSink
import to.holepunch.bare.kit.IPC
import to.holepunch.bare.kit.Worklet

/**
 * Runs netplay/worklet/index.js in Bare Kit while network play is on, and passes bytes between it and
 * the game without looking into them. Everything about the worklet happens on one thread of its own,
 * so that a slow reader in the game does not stop the activity.
 */
class NetWorklet(private val assets: AssetManager) : NetSink {
    private val thread = Handler(HandlerThread("worklet").apply { start() }.looper)
    private var worklet: Worklet? = null
    private var session = 0L // the game's number for the worklet
    private var ipc: IPC? = null
    private val waiting = ArrayDeque<ByteBuffer>()
    private var writing = false
    private var suspended = false
    private val suspendNow = Runnable {
        worklet?.suspend(0)
        suspended = worklet != null
    }

    override fun startWorklet(session: Long) {
        val start = FutureTask<Unit> {
            end()
            val code = assets.open("stars-net.bundle").use { it.readBytes() }
            val source = ByteBuffer.allocateDirect(code.size).apply { put(code); flip() }
            val started = Worklet(null)
            started.start("/stars-net.bundle", source, arrayOf())
            worklet = started
            this.session = session
            ipc = IPC(started).also(::read)
        }
        thread.post(start)
        start.get()
    }

    override fun sendToWorklet(data: ByteArray) {
        val buffer = ByteBuffer.allocateDirect(data.size).apply { put(data); flip() }
        thread.post {
            if (ipc != null) {
                waiting.add(buffer)
                write()
            }
        }
    }

    override fun stopWorklet() {
        thread.post(::end)
    }

    /** The worklet goes on for a moment, for who only looks at a message. */
    fun background() {
        thread.postDelayed(suspendNow, 5000)
    }

    fun foreground() {
        thread.removeCallbacks(suspendNow)
        thread.post {
            if (suspended) worklet?.resume()
            suspended = false
        }
    }

    /** Only one write at a time: another one during it mixes the bytes of both. */
    private fun write() {
        val to = ipc ?: return
        if (writing) return
        val next = waiting.removeFirstOrNull() ?: return
        writing = true
        to.write(next) { error ->
            if (ipc === to) {
                writing = false
                if (error != null) {
                    Log.e(TAG, "write to the worklet", error)
                    end()
                } else {
                    thread.post(::write)
                }
            }
        }
    }

    private fun read(from: IPC) {
        from.read { data, error ->
            if (ipc !== from) return@read
            if (data == null) { // it has ended by itself
                if (error != null) Log.e(TAG, "read from the worklet", error)
                end()
                return@read
            }
            val bytes = ByteArray(data.remaining())
            data.get(bytes)
            Mobile.netFrameFromWorklet(session, bytes)
            thread.post { if (ipc === from) read(from) }
        }
    }

    private fun end() {
        val old = worklet ?: return
        ipc?.close()
        ipc = null
        worklet = null
        waiting.clear()
        writing = false
        suspended = false
        old.terminate()
        Mobile.netWorkletEnded(session)
    }

    private companion object {
        const val TAG = "NetWorklet"
    }
}
