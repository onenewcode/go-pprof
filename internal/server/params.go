package server

import "strconv"

func parsePositiveInt(raw string, fallback int, max int) int {
	if raw == "" {
		return fallback
	}

	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return fallback
	}
	if value > max {
		return max
	}

	return value
}
