package goal

// Both hosts, the live one and the fake the tests drive, satisfy the interface the app is written against.
var (
	_ host = ctxHost{}
	_ host = (*fakeHost)(nil)
)
