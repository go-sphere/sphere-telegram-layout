package dash

import (
	"strings"

	"github.com/go-sphere/httpx"
)

// cacheStatic lets browsers keep the files in assets/, which Vite names after
// their content, and makes them ask again for every other file. Without it they
// load the whole dashboard on each visit: embedded files have no modification
// time to revalidate by.
func cacheStatic(next httpx.Handler) httpx.Handler {
	return func(ctx httpx.Context) error {
		if strings.HasPrefix(ctx.Path(), "/dash/assets/") {
			ctx.SetHeader("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			ctx.SetHeader("Cache-Control", "no-cache")
		}
		return next(ctx)
	}
}
