package mobile

import "github.com/recompgames/stars-recomp-go/netplay"

// NetSink is the side of the activity: it runs the worklet with the network
// program and hands bytes to it, without looking into them. All three calls come
// from goroutines of the game. SendToWorklet must keep the order. session is to be
// repeated in what the activity says about this worklet.
type NetSink interface {
	StartWorklet(session int) error
	SendToWorklet(data []byte)
	StopWorklet()
}

var bridge *netplay.WorkletBridge // like app

// SetNetSink makes play over the internet possible.
func SetNetSink(s NetSink) {
	bridge = netplay.NewWorkletBridge(s)
	app.NewPear = bridge.Pear
}

// NetFrameFromWorklet takes bytes from the worklet, in order.
func NetFrameFromWorklet(session int, data []byte) { bridge.Received(session, data) }

// NetWorkletEnded says that the worklet has ended.
func NetWorkletEnded(session int) { bridge.Ended(session) }
