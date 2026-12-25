package mobile

import "github.com/recompgames/stars-recomp-go/netplay"

// NetSink is the side of the activity: it runs the worklet with the network
// program and hands bytes to it, without looking into them. All three calls come
// from goroutines of the game. SendToWorklet must keep the order.
type NetSink interface {
	StartWorklet() error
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
func NetFrameFromWorklet(data []byte) { bridge.Received(data) }

// NetWorkletEnded says that the worklet has ended.
func NetWorkletEnded() { bridge.Ended() }
