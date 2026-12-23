module github.com/ehabterra/apispec/testdata/external_type_name_clash

go 1.24.3

require (
	example.net/b v0.0.0
	example.org/a v0.0.0
)

replace (
	example.net/b => ./b
	example.org/a => ./a
)
