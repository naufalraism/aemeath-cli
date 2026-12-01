module github.com/naufalraism/aemeath-cli/oracle

go 1.27.0

require (
	github.com/getkin/kin-openapi v0.153.0
	github.com/naufalraism/aemeath v0.24.0
	github.com/naufalraism/aemeath-cli v0.0.0
	github.com/oasdiff/oasdiff v1.41.0
)

// The CLI itself, from this checkout.
replace github.com/naufalraism/aemeath-cli => ../
