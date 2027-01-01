package app

import (
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/bench"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
)

// benchmarks connects `optimize verify` with the benchmark module.
var benchmarks = benchAPI{
	Resolve: func(c *cli.Ctx, ref string) (measured, error) {
		r, err := bench.Resolve(c, ref)
		if err != nil {
			return measured{}, err
		}
		return measured{Ref: r.Ref, IDs: r.IDs, First: r.First, Last: r.Last, Real: r.Real, Capped: r.Capped, P1: r.P1, Bottleneck: r.Bottleneck, raw: r}, nil
	},
	Compare: func(a, b measured) verdict {
		ra, okA := a.raw.(bench.RunSet)
		rb, okB := b.raw.(bench.RunSet)
		if !okA || !okB {
			return verdict{Overall: "inconclusive"}
		}
		overall, reasons, detail := bench.Judge(ra, rb)
		return verdict{Overall: overall, Reasons: reasons, Detail: detail}
	},
}
