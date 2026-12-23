module github.com/ehabterra/apispec/testdata/registry_name_clash

go 1.24

require example.org/other v1.0.0

replace example.org/other => ./other
