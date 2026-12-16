//go:build go1.27 && !http2legacy

package main

// The gRPC implementation relies on http2.TrailerPrefix, which is not part of
// the replacement HTTP/2 server introduced in Go 1.27. Keep the rest of Devzat
// building on that toolchain; the legacy gRPC server remains available when
// building with -tags=http2legacy.

type PluginCMD struct {
	argsInfo string
	info     string
}

var PluginCMDs = map[string]PluginCMD{}

func rpcInit() {}

func runPluginCMDs(_ *User, _ string, _ string) (found bool) {
	return false
}

func sendMessageToPlugins(_ PluginMessage, _ string) {}

func getMiddlewareResult(msg PluginMessage, _ string) string {
	return msg.text
}
