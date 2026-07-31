// Package handler holds the HTTP handlers.
//
// A handler does four things and nothing else: read the request, call one use case,
// map the result to a DTO, and return. No business rules, no database access, no
// status-code decisions — those last go through response.Fail, which owns the
// domain-error mapping for the whole service.
package handler

import (
	"slices"
	"strconv"

	"github.com/gofiber/fiber/v3"
)

// queryInt reads an integer query parameter.
//
// A malformed value falls back to the default rather than erroring. `?page=abc` is
// almost always a broken link or a crawler, and answering 400 to a crawler that
// mangled a URL is noise; page numbers are clamped downstream anyway, so the worst
// case is page 1.
func queryInt(c fiber.Ctx, key string, fallback int) int {
	raw := c.Query(key)
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return n
}

// sortStrings sorts in place. A thin alias so call sites read as intent.
func sortStrings(s []string) { slices.Sort(s) }
