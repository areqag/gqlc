// Package dfacache bounds what ANTLR's adaptive prediction keeps between
// parses.
//
// A generated parser shares one DFA per decision across every parser of its
// grammar, and keeps every state any parse ever built. States built while
// predicting over deep bracket nesting hold deep prediction-context stacks, so
// a process that parses many distinct nested inputs grows without bound:
// measured 2026-12-04 at d88656cf, 2000 random mutants of a 120-deep Cypher
// expression left 1.2 GB live, and a fuzz worker reached about 11 GB (bd
// gqlc-jjot2.43). gqlc parses a fixed set of files and exits; a fuzz worker or
// any long-lived process does not.
package dfacache

import (
	"sync"

	"github.com/antlr4-go/antlr/v4"
)

// Cache is one grammar's prediction cache: a DFA per decision and the
// prediction contexts its states share, dropped when it outgrows a bound.
type Cache struct {
	maxStates int
	once      sync.Once
	atn       *antlr.ATN

	// mu is held shared by every parse using dfa and contexts, and
	// exclusively to build, count or drop them: ANTLR guards the states it
	// adds with locks of its own that a reader outside the package cannot take.
	mu       sync.RWMutex
	dfa      []*antlr.DFA
	contexts *antlr.PredictionContextCache
}

// New returns a Cache that drops its DFA after a parse leaves more than
// maxStates states in it.
func New(maxStates int) *Cache {
	return &Cache{maxStates: maxStates}
}

// Parse points p's prediction at c, through interp (the address of p's
// embedded BaseParser.Interpreter), and runs parse.
//
// The bound is checked after parse returns, only when no other parse is using
// c at that moment; under parses that overlap without a gap, c is not trimmed.
func (c *Cache) Parse(p antlr.Parser, interp **antlr.ParserATNSimulator, parse func()) {
	c.once.Do(func() {
		// Drop and States read what this writes, under mu (bd gqlc-jjot2.56).
		c.mu.Lock()
		defer c.mu.Unlock()
		c.atn = p.GetATN()
		c.reset()
	})
	defer c.trim()
	c.mu.RLock()
	defer c.mu.RUnlock()
	*interp = antlr.NewParserATNSimulator(p, c.atn, c.dfa, c.contexts)
	parse()
}

// Drop empties c, as a parse that leaves it over its bound does.
func (c *Cache) Drop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.atn != nil {
		c.reset()
	}
}

// States returns how many DFA states c holds.
func (c *Cache) States() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.states()
}

func (c *Cache) trim() {
	if !c.mu.TryLock() {
		return
	}
	defer c.mu.Unlock()
	if c.states() > c.maxStates {
		c.reset()
	}
}

func (c *Cache) states() int {
	n := 0
	for _, d := range c.dfa {
		n += d.Len()
	}
	return n
}

func (c *Cache) reset() {
	c.dfa = make([]*antlr.DFA, len(c.atn.DecisionToState))
	for i, s := range c.atn.DecisionToState {
		c.dfa[i] = antlr.NewDFA(s, i)
	}
	c.contexts = antlr.NewPredictionContextCache()
}
