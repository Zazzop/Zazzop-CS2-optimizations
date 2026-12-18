package app

import (
	"errors"

	"github.com/Zazzop/cs2opt/internal/cli"
)

var benchmarks = benchAPI{
	Resolve: func(*cli.Ctx, string) (measured, error) { return measured{}, errors.New("not wired") },
	Compare: func(measured, measured) verdict { return verdict{Overall: "inconclusive"} },
}
