package parser

import "fmt"

// Option configures one parse.
type Option func(*config)

type config struct {
	maxDepth      int
	maxPathLength int
}

// DefaultMaxDepth is the deepest bracket nesting a parse admits unless MaxDepth
// says otherwise. It is the bound the schema parser's pre-scan applies
// (internal/grammar/nesting.MaxDepth), where the deepest GQL in the tree nests
// 5 deep (measured 2026-11-04 at 5f74aed0).
const DefaultMaxDepth = 128

// DefaultMaxPathLength is the most separators one path may carry unless
// MaxPathLength says otherwise. It is the bound the schema parser's pre-scan
// applies (internal/schema/gql.maxPathRun), where the longest path in the tree
// carries 5 (measured 2026-11-04 at b03688e5).
const DefaultMaxPathLength = 32

// MaxDepth bounds nesting: a bracket that opens more than n deep fails the
// parse with a *SyntaxError carrying ErrTooDeep, at the bracket. A bracket is
// what a production opens and closes as one, such as ( ) or -[ ]->: each
// production counts the brackets it opens (openBracket, descend), so a < that
// is a comparison operator is not one. n must be at least 1.
func MaxDepth(n int) Option {
	return func(c *config) { c.maxDepth = n }
}

// MaxPathLength bounds paths: a separator that takes a path past n separators
// fails the parse with a *SyntaxError carrying ErrPathTooLong, at the
// separator. A path is what a path production reads, such as /a/b/c in an
// <absolute directory path>: each path production counts its separators
// (pathRun), so a division a / b is not one. n must be at least 1.
func MaxPathLength(n int) Option {
	return func(c *config) { c.maxPathLength = n }
}

func newConfig(opts []Option) (config, error) {
	c := config{maxDepth: DefaultMaxDepth, maxPathLength: DefaultMaxPathLength}
	for _, o := range opts {
		o(&c)
	}
	if c.maxDepth < 1 {
		return c, fmt.Errorf("parser: MaxDepth(%d): the bound must be at least 1", c.maxDepth)
	}
	if c.maxPathLength < 1 {
		return c, fmt.Errorf("parser: MaxPathLength(%d): the bound must be at least 1", c.maxPathLength)
	}
	return c, nil
}
