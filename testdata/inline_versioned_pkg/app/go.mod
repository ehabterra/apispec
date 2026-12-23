module example.com/app

go 1.24

require (
	example.org/ext/foo.v4 v1.0.0
	example.org/ext/lib/v2 v2.0.0
)

replace example.org/ext/lib/v2 => ../lib/v2

replace example.org/ext/foo.v4 => ../foo.v4
