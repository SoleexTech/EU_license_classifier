module github.com/SoleexTech/EU_license_classifier/scripts/cryptocatalog

go 1.27

toolchain go1.27.4

require (
	github.com/SoleexTech/EU_license_classifier v0.1.0
	golang.org/x/crypto v0.59.0
)

require golang.org/x/sys v0.50.0 // indirect

replace github.com/SoleexTech/EU_license_classifier => ../..
