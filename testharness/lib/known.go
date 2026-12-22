package lib

import "fmt"

// Known records an expectation that the node is known not to meet yet; it never fails the journey.
// ref names the issue that tracks the deviation.
func (c *Checks) Known(name string, ok bool, ref string) bool {
	if ok {
		fmt.Printf("✅ %s (known deviation %s no longer reproduces)\n", name, ref)
		return true
	}
	fmt.Printf("⚠️  %s: known deviation, %s\n", name, ref)
	c.known = append(c.known, name)
	return false
}

// KnownDeviations lists the expectations recorded with Known that did not hold.
func (c *Checks) KnownDeviations() []string { return c.known }
