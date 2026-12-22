// separate module, so that tamago itself does not depend on a network stack
module github.com/usbarmory/tamago/muen/net

go 1.27.4

require (
	github.com/usbarmory/go-net v0.0.0-20261220103451-5905bdfec897
	github.com/usbarmory/tamago v1.27.5-0.20261126155245-e0eaf1047f13
)

require (
	github.com/google/btree v1.1.2 // indirect
	github.com/soypat/lneto v0.4.0 // indirect
	golang.org/x/exp v0.0.0-20250711185948-6ae5c78190dc // indirect
	golang.org/x/sys v0.48.0 // indirect
	golang.org/x/time v0.15.0 // indirect
	gvisor.dev/gvisor v0.0.0-20261123062844-83df8eae069e // indirect
)

replace github.com/usbarmory/tamago => ../..
