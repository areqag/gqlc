package dfacache

import "github.com/antlr4-go/antlr/v4"

// Contexts is the prediction-context cache c's DFA states share now.
func (c *Cache) Contexts() *antlr.PredictionContextCache {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.contexts
}
