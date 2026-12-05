package dfacache

// Contexts is the prediction-context cache c's DFA states share now. It is
// returned as any so that this file imports nothing: an in-package test that
// imports third-party code blinds govulncheck to the package (bd gqlc-m5rc).
func (c *Cache) Contexts() any {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.contexts
}
