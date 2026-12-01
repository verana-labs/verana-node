package types

// IsISO4217Currency reports whether code is an active ISO-4217 alpha-3 currency code.
func IsISO4217Currency(code string) bool {
	_, ok := iso4217Currencies[code]
	return ok
}
