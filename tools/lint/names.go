//go:build ruleguard

package gorules

import "github.com/quasilyte/go-ruleguard/dsl"

func operationName(m dsl.Matcher) {
	m.Match(
		`func $name($*_) $*_ { $*_ }`,
		`func ($_ $_) $name($*_) $*_ { $*_ }`,
		`func ($*_) $name($*_) { $*_ }`,
		`func ($*_) $name($*_) $*_ { $*_ }`,
	).
		Where(m["name"].Text.Matches(`(?i)^(fetch|request)`)).
		At(m["name"]).
		Report("name the operation directly instead of starting with Fetch or Request")
	m.Match(`interface { $*methods }`).
		Where(m["methods"].Text.Matches(`(?im)(?:^|[;\n])[ \t]*(fetch|request)[[:alnum:]_]*[ \t]*\(`)).
		Report("name interface methods directly instead of starting with Fetch or Request")
}
