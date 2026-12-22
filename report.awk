# Turns `go test -bench` output into a compact table, one row per benchmark:
#
#   go test -run '^$' -bench . | awk -f report.awk
#
# Columns are per element (one campaign); IPC is instructions per cycle.
# A dash means the benchmark did not report that metric.

function cell(unit, width) {
	return (unit in m) ? sprintf("%" width ".2f", m[unit]) : sprintf("%" width "s", "-")
}

/ns\/elem/ {
	# A result line is: name, iterations, then "value unit" pairs.
	delete m
	for (i = 3; i < NF; i += 2) m[$(i + 1)] = $i

	name = $1
	sub(/^Benchmark/, "", name)
	sub(/-[0-9]+$/, "", name) # drop the GOMAXPROCS suffix

	if (!header_printed++)
		printf "%-44s %8s %8s %8s %8s %8s %6s\n", "", "ns/elem", "L1miss", "LLCmiss", "TLBmiss", "BRmiss", "IPC"

	printf "%-44s %s %s %s %s %s %s\n", name,
		cell("ns/elem", 8), cell("L1miss/elem", 8), cell("LLCmiss/elem", 8),
		cell("TLBmiss/elem", 8), cell("BRmiss/elem", 8), cell("instr/cycle", 6)
}
