package tools

import "sort"

func topThree(texts []string) []string {
	counts := make(map[string]int)
	order := make([]string, 0, len(texts))
	for _, t := range texts {
		if _, seen := counts[t]; !seen {
			order = append(order, t)
		}
		counts[t]++
	}

	sort.SliceStable(order, func(i, j int) bool {
		return counts[order[i]] > counts[order[j]]
	})

	if len(order) > 3 {
		order = order[:3]
	}
	return order
}
