package stats

import (
	"cmp"
	"math/big"
	"slices"

	"github.com/enott2912-beep/faultscope/internal/parser"
)

const DefaultTopResourcesLimit = 10

type Stats struct {
	TotalRequests int
	ResponseSize  ResponseSizeStats
	Resources     []ResourceStat
	ResponseCodes []ResponseCodeStat
}

type ResponseSizeStats struct {
	Average float64
	Max     int64
	P95     float64
}

type ResourceStat struct {
	Resource string
	Count    int
}

type ResponseCodeStat struct {
	Status int
	Count  int
}

type Aggregator struct {
	totalRequests  int
	totalSize      big.Int
	sizeDelta      big.Int
	maxSize        int64
	responseSizes  []int64
	resourceCounts map[string]int
	statusCounts   map[int]int
	topLimit       int
}

func NewAggregator() *Aggregator {
	return NewAggregatorWithLimit(DefaultTopResourcesLimit)
}

func NewAggregatorWithLimit(topLimit int) *Aggregator {
	if topLimit <= 0 {
		topLimit = DefaultTopResourcesLimit
	}
	return &Aggregator{
		resourceCounts: make(map[string]int),
		statusCounts:   make(map[int]int),
		topLimit:       topLimit,
	}
}

func (a *Aggregator) Add(record parser.LogRecord) {
	if a.totalRequests == 0 || record.ResponseSize > a.maxSize {
		a.maxSize = record.ResponseSize
	}
	a.totalRequests++
	a.totalSize.Add(&a.totalSize, a.sizeDelta.SetInt64(record.ResponseSize))
	a.responseSizes = append(a.responseSizes, record.ResponseSize)
	a.resourceCounts[record.Resource]++
	a.statusCounts[record.Status]++
}

func (a *Aggregator) Result() Stats {
	if a.totalRequests == 0 {
		return Stats{
			Resources:     []ResourceStat{},
			ResponseCodes: []ResponseCodeStat{},
		}
	}

	sizes := slices.Clone(a.responseSizes)
	slices.Sort(sizes)

	resources := make([]ResourceStat, 0, len(a.resourceCounts))
	for resource, count := range a.resourceCounts {
		resources = append(resources, ResourceStat{
			Resource: resource,
			Count:    count,
		})
	}
	slices.SortFunc(resources, func(x, y ResourceStat) int {
		if c := cmp.Compare(y.Count, x.Count); c != 0 {
			return c
		}
		return cmp.Compare(x.Resource, y.Resource)
	})
	if len(resources) > a.topLimit {
		resources = resources[:a.topLimit]
	}

	responseCodes := make([]ResponseCodeStat, 0, len(a.statusCounts))
	for status, count := range a.statusCounts {
		responseCodes = append(responseCodes, ResponseCodeStat{
			Status: status,
			Count:  count,
		})
	}
	slices.SortFunc(responseCodes, func(x, y ResponseCodeStat) int {
		return cmp.Compare(x.Status, y.Status)
	})

	return Stats{
		TotalRequests: a.totalRequests,
		ResponseSize: ResponseSizeStats{
			Average: roundedAverage(&a.totalSize, a.totalRequests),
			Max:     a.maxSize,
			P95:     percentileNearestRank95(sizes),
		},
		Resources:     resources,
		ResponseCodes: responseCodes,
	}
}

func percentileNearestRank95(sorted []int64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	rank := (19*len(sorted) + 19) / 20
	return float64(sorted[rank-1])
}

func roundedAverage(total *big.Int, count int) float64 {
	if count <= 0 || total.Sign() == 0 {
		return 0
	}

	n := big.NewInt(int64(count))

	scaled := new(big.Int).Mul(total, big.NewInt(200))
	scaled.Add(scaled, n)
	denominator := new(big.Int).Lsh(n, 1)
	cents := new(big.Int).Quo(scaled, denominator)

	value, _ := new(big.Float).SetInt(cents).Float64()
	return value / 100
}
