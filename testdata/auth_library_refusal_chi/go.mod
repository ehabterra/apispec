module example.com/libfix

go 1.21

require (
	github.com/go-chi/chi/v5 v5.2.3
)

require example.com/respond v0.0.0

replace example.com/respond => ./respond
