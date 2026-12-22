# Reads a coverage profile of Go, prints the coverage of every package, and fails
# when one is below its target. The commands in cmd/ only connect the packages,
# and the end-to-end tests cover them.
#
# A line looks like this: module/internal/fixed/money.go:12.34,15.2 3 1
# The last two numbers are the statements in the block, and how often it ran.
NR == 1 { next }
{
	statements[$1] = $2
	if ($3 > 0) ran[$1] = 1 # A block is listed once per test program.
}
END {
	for (block in statements) {
		package = block
		sub(/\/[^\/]*$/, "", package)
		total[package] += statements[block]
		if (block in ran) covered[package] += statements[block]
	}
	for (package in total) {
		target = package ~ /internal\/(engine|ledger|fixed)$/ ? 90 : 70
		percent = 100 * covered[package] / total[package]
		low = percent < target
		failed += low
		printf "%5.1f%% of %d%%  %s%s\n", percent, target, package, low ? "  TOO LOW" : ""
		packages++
	}
	if (!packages) print "the profile is empty"
	exit failed > 0 || !packages
}
