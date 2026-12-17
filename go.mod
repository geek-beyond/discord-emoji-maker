module github.com/geek-beyond/discord-emoji-maker

go 1.27.5

require (
	github.com/disgoorg/disgo v0.20.0
	github.com/quasilyte/go-ruleguard/dsl v0.3.23
	github.com/syumai/workers-go v0.36.0
	golang.org/x/image v0.49.0
)

require (
	github.com/disgoorg/json/v2 v2.0.0 // indirect
	github.com/disgoorg/omit v1.0.0 // indirect
	github.com/disgoorg/snowflake/v2 v2.0.3 // indirect
	github.com/sivchari/mimic v0.1.1 // indirect
	golang.org/x/mod v0.43.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)

tool (
	github.com/sivchari/mimic/cmd/mimic
	github.com/syumai/workers-go/cmd/workers-assets-gen
)
