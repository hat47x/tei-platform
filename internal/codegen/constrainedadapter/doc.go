// Package constrainedadapter holds the C adapter and the Go test that builds it
// together with generated rules and runs it. The adapter itself is C; this
// package exists so `go test` can drive the compiler the same way the cemit
// tests do, and so the adapter is checked in one place rather than in each
// host's integration test.
package constrainedadapter
