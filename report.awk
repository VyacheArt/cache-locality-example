# Turns `go test -bench` output into a compact table:
#   go test -run '^$' -bench . | awk -f report.awk
/elem/ {
	delete m
	for (i = 3; i < NF; i += 2) m[$(i + 1)] = $i
	name = $1; sub(/^Benchmark/, "", name); sub(/-[0-9]+$/, "", name)
	if (!hdr++) printf "%-44s %8s %8s %8s %8s %8s %6s\n", "", "ns/elem", "L1miss", "LLCmiss", "TLBmiss", "BRmiss", "IPC"
	printf "%-44s %8.2f %8.2f %8.2f %8.2f %8.2f %6.2f\n", name, m["ns/elem"], m["L1miss/elem"], m["LLCmiss/elem"], m["TLBmiss/elem"], m["BRmiss/elem"], m["instr/cycle"]
}
