module example.com/app

go 1.24

require (
	other.net/bbb/v2 v2.0.0
	example.org/ext/foo.v4 v1.0.0
	example.org/ext/lib/v2 v2.0.0
	github.com/gofrs/uuid/v5 v5.0.0
)

replace github.com/gofrs/uuid/v5 => ../uuid5

replace example.org/ext/lib/v2 => ../lib/v2

replace example.org/ext/foo.v4 => ../foo.v4

replace other.net/bbb/v2 => ../bbb
