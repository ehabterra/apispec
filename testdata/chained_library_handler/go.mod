module github.com/ehabterra/apispec/testdata/chained_library_handler

go 1.24

require example.org/lib v0.0.0

replace example.org/lib => ./lib
