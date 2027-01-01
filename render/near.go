package render

import "strings"

// near là phần cuối lời báo một tên gõ sai: những tên gần nó nhất, ": did you mean x?"; "" khi không tên nào gần.
func near(word string, names []string) string {
	var best []string
	least := min(3, 1+(len(word)+2)/4) // một từ ngắn mà khác hai chữ đã là một từ khác
	for _, name := range names {
		switch d := distance(word, name); {
		case d < least && d < len(word):
			best, least = []string{name}, d
		case d == least && len(best) > 0 && len(best) < 3:
			best = append(best, name)
		}
	}
	if best == nil {
		return ""
	}
	return ": did you mean " + strings.Join(best, " or ") + "?"
}

// distance là số chữ phải thêm, bớt hay thay để a thành b.
func distance(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range len(a) {
		corner := row[0]
		row[0] = i + 1
		for j := range len(b) {
			change := corner
			if a[i] != b[j] {
				change++
			}
			corner = row[j+1]
			row[j+1] = min(change, row[j]+1, row[j+1]+1)
		}
	}
	return row[len(b)]
}
