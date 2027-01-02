//go:build !(dot && cannoli && brownie && laser) && !(dot && lidar) && !(dot && donut && pascal)

package speaker

// HasLineIn is false: this board's jack, where it has one, only plays.
const HasLineIn = false

var boardLineIn *lineInPath
