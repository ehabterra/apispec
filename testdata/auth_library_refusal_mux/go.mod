module example.com/libfix

go 1.21

require (
	github.com/gorilla/mux v1.8.1
)

require example.com/respond v0.0.0

replace example.com/respond => ./respond
