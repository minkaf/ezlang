package interpreter

import "sort"

// maxSuggestDistance is how many edits a typo may be away from a real name.
// More than 2 and the "suggestion" is usually an unrelated word.
const maxSuggestDistance = 2

// closest returns the candidate nearest to word, or "" if none is within
// maxSuggestDistance. It takes plain strings so the same function can later
// suggest argument names and data group fields, not only builtins.
func closest(word string, candidates []string) string {
	// A map gives keys in random order. Sorting makes ties always resolve to
	// the same name, so error messages (and tests) don't change between runs.
	sorted := append([]string(nil), candidates...)
	sort.Strings(sorted)

	best, bestDistance := "", maxSuggestDistance+1
	for _, c := range sorted {
		// Strict < keeps the first (alphabetical) name among equally close ones.
		if d := levenshtein(word, c); d < bestDistance {
			best, bestDistance = c, d
		}
	}
	return best
}

// levenshtein counts the single-character edits (insert, delete, replace)
// needed to turn str1 into str2. It works on bytes, which is fine while
// identifiers are ASCII.
func levenshtein(str1, str2 string) int {
	m, n := len(str1), len(str2)
	// dp[i][j] is the distance between the first i bytes of str1 and the
	// first j bytes of str2.
	dp := make([][]int, m+1)
	for i := range m + 1 {
		dp[i] = make([]int, n+1)
	}
	for i := range m + 1 {
		dp[i][0] = i
	}
	for j := range n + 1 {
		dp[0][j] = j
	}
	for i := 1; i < m+1; i++ {
		for j := 1; j < n+1; j++ {
			cost := 0
			if str1[i-1] != str2[j-1] {
				cost = 1
			}
			dp[i][j] = min(
				dp[i-1][j]+1,      // delete
				dp[i][j-1]+1,      // insert
				dp[i-1][j-1]+cost, // replace (or keep, if equal)
			)
		}
	}
	return dp[m][n]
}
