package main

// The notification area icon is Windows only.
func startTray(open, stop func()) (func(), bool) { return func() {}, false }
