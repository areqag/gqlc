package dfacache_test

import (
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/antlr4-go/antlr/v4"
	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/grammar/cypher/gen"
	"github.com/chibidi-io/gqlc/internal/grammar/dfacache"
	"github.com/chibidi-io/gqlc/internal/grammar/lexfold"
)

// nested is a distinct 16-deep Cypher expression per i: the bits of i choose
// each level's bracket, so every i leaves states the others did not.
func nested(i int) string {
	var b strings.Builder
	b.WriteString("RETURN ")
	for d := 0; d < 16; d++ {
		b.WriteString([]string{"[", "(", "{a:", "[1,"}[(i>>(d%8)+d)%4])
	}
	return b.String()
}

func parse(c *dfacache.Cache, src string) {
	lex := lexfold.NewCypherLexer(lexfold.NewStream(strings.NewReader(src), lexfold.Cypher))
	lex.RemoveErrorListeners()
	cp := gen.NewCypherParser(antlr.NewCommonTokenStream(lex, antlr.TokenDefaultChannel))
	cp.RemoveErrorListeners()
	c.Parse(cp, &cp.Interpreter, func() { cp.OC_Cypher() })
}

// TestCacheStaysBounded parses distinct nested inputs until the cache has
// been dropped several times. A parse may carry the cache past its bound, and
// is then the one that drops it, so none leaves it over.
func TestCacheStaysBounded(t *testing.T) {
	const bound = 300
	c := dfacache.New(bound)
	parse(c, nested(0))
	require.NotZero(t, c.States(), "a parse left no state in the cache: the parser predicted through another DFA")
	peak, drops, prev := 0, 0, 0
	for i := 1; i < 60; i++ {
		contexts := c.Contexts()
		parse(c, nested(i))
		n := c.States()
		peak = max(peak, n)
		if n < prev {
			drops++
			// The states' prediction contexts are most of what they hold.
			require.NotSame(t, contexts, c.Contexts(), "the cache dropped its DFA but kept the prediction contexts its states built")
		}
		prev = n
	}
	require.LessOrEqual(t, peak, bound, "the cache held %d states after a parse, over its bound of %d", peak, bound)
	require.GreaterOrEqual(t, drops, 3, "the cache was dropped %d times; the inputs no longer outgrow the bound, so this test proves nothing", drops)
}

// TestCacheUnderConcurrentParses is for the race detector: parses share the
// cache while drops replace it. Whichever parse finishes last finds no other
// in flight, so its check runs and the bound holds once all are done.
func TestCacheUnderConcurrentParses(t *testing.T) {
	c := dfacache.New(100)
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Go(func() {
			for i := 0; i < 20; i++ {
				parse(c, nested(g*20+i))
			}
		})
	}
	wg.Wait()
	require.LessOrEqual(t, c.States(), 100)
}

// TestDropAndStatesDuringTheFirstParse is for the race detector: the first
// parse on a fresh cache builds its DFA while another goroutine is dropping
// and counting it (bd gqlc-jjot2.56). The parse waits until that goroutine is
// running, so the two overlap rather than run one after the other.
func TestDropAndStatesDuringTheFirstParse(t *testing.T) {
	c := dfacache.New(100)
	var running, stop atomic.Bool
	done := make(chan struct{})
	go func() {
		defer close(done)
		for !stop.Load() {
			c.Drop()
			c.States()
			running.Store(true)
		}
	}()
	for !running.Load() {
		runtime.Gosched()
	}
	parse(c, nested(0))
	stop.Store(true)
	<-done
	require.LessOrEqual(t, c.States(), 100)
}
