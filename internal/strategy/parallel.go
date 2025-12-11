package strategy

// ParallelStrategy implies no dependencies exist, so any order is valid.
// It often defaults to Alphabetical for deterministic logs.
type ParallelStrategy struct {
	AlphabeticalStrategy
}

func (s *ParallelStrategy) Name() string {
	return "parallel"
}