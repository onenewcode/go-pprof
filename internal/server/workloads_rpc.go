package server

import "strings"

func fixedPayload(size int) string {
	if size <= 0 {
		return ""
	}

	var builder strings.Builder
	builder.Grow(size)
	for builder.Len() < size {
		builder.WriteString("payload-")
	}

	payload := builder.String()
	if len(payload) > size {
		payload = payload[:size]
	}
	return payload
}
